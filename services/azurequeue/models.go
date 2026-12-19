package azurequeue

import (
	"encoding/xml"
	"time"
)

// QueueInfo is a read-only snapshot of a queue's metadata, returned by
// StorageBackend.ListQueues. It intentionally excludes the queue's message
// slice so callers cannot mutate backend state through it.
type QueueInfo struct {
	CreatedAt time.Time
	Metadata  map[string]string
	Name      string
}

// QueueProperties is what Get Queue Metadata reports.
type QueueProperties struct {
	Metadata                map[string]string
	ApproximateMessageCount int
}

// MessageInfo is a read-only snapshot of a message, returned by the
// StorageBackend message accessors. PopReceipt is empty for Peek Messages
// (peeking never assigns one -- see AZURE.md section 2), and Text is only
// populated for Get/Peek (Put/Update return no body, only metadata, mirroring
// real Azure Queue Storage).
type MessageInfo struct {
	InsertionTime   time.Time
	ExpirationTime  time.Time
	TimeNextVisible time.Time
	ID              string
	PopReceipt      string
	Text            string
	DequeueCount    int64
}

// storedMessage is the backend's internal representation of a queued
// message. Text is stored verbatim: the wire protocol (and every real SDK)
// base64-encodes message bodies by default, but this backend treats it as an
// opaque string and never decodes/re-encodes it (see AZURE.md/PARITY.md).
type storedMessage struct {
	InsertionTime   time.Time
	ExpirationTime  time.Time
	NextVisibleTime time.Time
	ID              string
	PopReceipt      string
	Text            string
	DequeueCount    int64
	seq             uint64
}

// info returns a read-only MessageInfo snapshot. includePopReceipt is false
// for Peek Messages (which never assigns/exposes one).
func (m *storedMessage) info(includePopReceipt bool) MessageInfo {
	mi := MessageInfo{
		ID:              m.ID,
		InsertionTime:   m.InsertionTime,
		ExpirationTime:  m.ExpirationTime,
		DequeueCount:    m.DequeueCount,
		Text:            m.Text,
		TimeNextVisible: m.NextVisibleTime,
	}
	if includePopReceipt {
		mi.PopReceipt = m.PopReceipt
	}

	return mi
}

// isVisible reports whether m is visible (not currently hidden by an
// in-flight dequeue's visibility timeout) as of now.
func (m *storedMessage) isVisible(now time.Time) bool {
	return !m.NextVisibleTime.After(now)
}

// isExpired reports whether m has reached or exceeded its message TTL as of
// now, swept by Janitor. The exact expiration instant counts as expired
// (!now.Before(...), not now.After(...)) so a message can never be read,
// deleted, or updated at exactly its ExpirationTime -- matching real Azure
// Queue Storage, which deletes a message once its TTL elapses and does not
// allow updates after expiration.
func (m *storedMessage) isExpired(now time.Time) bool {
	return !now.Before(m.ExpirationTime)
}

// storedQueue is the backend's internal representation of a queue. Messages
// is kept in insertion order so Get/Peek Messages serve the oldest visible
// message first, matching Azure Queue Storage's approximately-FIFO ordering.
type storedQueue struct {
	CreatedAt time.Time
	Metadata  map[string]string `json:"Metadata,omitempty"`
	Name      string
	ACL       []SignedIdentifier `json:"ACL,omitempty"`
	Messages  []*storedMessage
	idx       queueIndex
}

// --- Azure Queue REST XML wire shapes ---
//
// These mirror the wire shape of Azure Storage's "EnumerationResults",
// "QueueMessagesList", and "Error" bodies closely enough for
// azure-sdk-for-go (and Azurite-targeting SDKs generally) to parse
// successfully. Timestamps use net/http.TimeFormat (RFC1123-with-GMT),
// matching services/azureblob's Last-Modified formatting and the shape real
// Azure Queue Storage timestamps take.

// azureError is the standard Azure Storage REST error body.
type azureError struct {
	XMLName xml.Name `xml:"Error"`
	Code    string   `xml:"Code"`
	Message string   `xml:"Message"`
}

// enumerationResults is the top-level shape returned by List Queues.
type enumerationResults struct {
	XMLName         xml.Name   `xml:"EnumerationResults"`
	ServiceEndpoint string     `xml:"ServiceEndpoint,attr"`
	Prefix          string     `xml:"Prefix"`
	Marker          string     `xml:"Marker"`
	MaxResults      *int       `xml:"MaxResults,omitempty"`
	Queues          *queueList `xml:"Queues"`
	NextMarker      string     `xml:"NextMarker"`
}

type queueList struct {
	Queue []queueEntry `xml:"Queue"`
}

type queueEntry struct {
	Metadata *metadataXML `xml:"Metadata"`
	Name     string       `xml:"Name"`
}

// metadataXML renders metadata as <Metadata><key>value</key>...</Metadata>.
type metadataXML struct {
	Items []metadataItem `xml:",any"`
}

type metadataItem struct {
	XMLName xml.Name
	Value   string `xml:",chardata"`
}

// AccessPolicy is a stored access policy's validity and permissions.
type AccessPolicy struct {
	Start      string `xml:"Start,omitempty"      json:"Start,omitempty"`
	Expiry     string `xml:"Expiry,omitempty"     json:"Expiry,omitempty"`
	Permission string `xml:"Permission,omitempty" json:"Permission,omitempty"`
}

// SignedIdentifier is one stored access policy of a queue ACL.
type SignedIdentifier struct {
	ID           string       `xml:"Id"           json:"ID"`
	AccessPolicy AccessPolicy `xml:"AccessPolicy" json:"AccessPolicy"`
}

type signedIdentifiersXML struct {
	XMLName     xml.Name           `xml:"SignedIdentifiers"`
	Identifiers []SignedIdentifier `xml:"SignedIdentifier"`
}

// serviceStatsXML is the Get Queue Service Stats document.
type serviceStatsXML struct {
	XMLName        xml.Name `xml:"StorageServiceStats"`
	GeoReplication struct {
		Status       string `xml:"Status"`
		LastSyncTime string `xml:"LastSyncTime"`
	} `xml:"GeoReplication"`
}

// queueMessagesList is the top-level shape returned by Put/Get/Peek
// Messages -- always a list, even for Put Message's single-element result.
type queueMessagesList struct {
	XMLName  xml.Name          `xml:"QueueMessagesList"`
	Messages []queueMessageXML `xml:"QueueMessage"`
}

// queueMessageXML is one <QueueMessage> entry. Fields are populated
// selectively per operation (see Handler.messageXMLFor): PopReceipt/
// TimeNextVisible are omitted for Peek Messages, MessageText is omitted for
// Put Message's response (matching real Azure Queue Storage, which never
// echoes the body back on Put).
type queueMessageXML struct {
	MessageID       string `xml:"MessageId"`
	InsertionTime   string `xml:"InsertionTime"`
	ExpirationTime  string `xml:"ExpirationTime"`
	PopReceipt      string `xml:"PopReceipt,omitempty"`
	TimeNextVisible string `xml:"TimeNextVisible,omitempty"`
	DequeueCount    *int64 `xml:"DequeueCount,omitempty"`
	MessageText     string `xml:"MessageText,omitempty"`
}

// putMessageBody is the request body shape for Put Message:
// <QueueMessage><MessageText>...</MessageText></QueueMessage>.
type putMessageBody struct {
	XMLName     xml.Name `xml:"QueueMessage"`
	MessageText string   `xml:"MessageText"`
}
