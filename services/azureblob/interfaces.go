package azureblob

// Compile-time assertion: InMemoryBackend must implement StorageBackend.
var _ StorageBackend = (*InMemoryBackend)(nil)

// StorageBackend defines the interface for an Azure Blob Storage backend.
// Shaped after services/sqs's StorageBackend: a narrow, testable seam between
// the wire handler and storage, so handler tests can substitute a fake.
type StorageBackend interface {
	CreateContainerWith(name string, opts ContainerOptions) (ContainerInfo, error)
	DeleteContainer(name string, pre ...Precond) error
	ListContainers() []ContainerInfo
	ListContainersPage(opts ListContainersOptions) (ContainerPage, error)
	GetContainer(name string, pre ...Precond) (ContainerInfo, error)
	SetContainerMetadata(name string, md map[string]string, pre ...Precond) (ContainerInfo, error)
	SetContainerACL(name, publicAccess string, ids []SignedIdentifier, pre ...Precond) (ContainerInfo, error)
	LeaseContainer(container string, req LeaseRequest) (LeaseResult, error)

	PutBlobWith(container, blob string, data []byte, attrs BlobAttrs, pre ...Precond) (BlobInfo, error)
	GetBlobAt(container, blob, snapshot string, pre ...Precond) (BlobInfo, []byte, error)
	HeadBlobAt(container, blob, snapshot string, pre ...Precond) (BlobInfo, error)
	DeleteBlobAt(container, blob, snapshot, mode string, pre ...Precond) error
	ListBlobsPage(container string, opts ListBlobsOptions) (BlobPage, error)
	SetBlobProperties(container, blob string, attrs BlobAttrs, pre ...Precond) (BlobInfo, error)
	SetBlobMetadata(container, blob string, md map[string]string, pre ...Precond) (BlobInfo, error)
	SetBlobTier(container, blob, tier string, pre ...Precond) (string, BlobInfo, error)
	SnapshotBlob(container, blob string, md map[string]string, pre ...Precond) (BlobInfo, error)
	CopyBlob(
		srcContainer, srcBlob, srcSnapshot, dstContainer, dstBlob string, req CopyRequest, pre ...Precond,
	) (BlobInfo, error)
	CopyBlobData(dstContainer, dstBlob string, src ExternalBlob, req CopyRequest, pre ...Precond) (BlobInfo, error)
	AbortCopy(container, blob, copyID string, pre ...Precond) error
	SetBlobTierWith(container, blob string, req TierRequest, pre ...Precond) (string, BlobInfo, error)
	AppendBlock(container, blob string, data []byte, opts AppendOptions, pre ...Precond) (AppendResult, error)
	PutPage(container, blob string, start, end int64, data []byte, wipe bool, pre ...Precond) (BlobInfo, error)
	GetPageRanges(
		container, blob, snapshot string, from, to *int64, pre ...Precond,
	) ([]PageRange, BlobInfo, error)
	SetSequenceNumber(container, blob, action string, value *int64, pre ...Precond) (BlobInfo, error)
	GetPageRangesDiff(
		container, blob, snapshot, prevSnapshot string, from, to *int64, pre ...Precond,
	) (PageDiff, BlobInfo, error)
	UndeleteBlob(container, blob string) error
	ReadTail(container, blob string, n int64) (BlobInfo, []byte, error)
	ResizePageBlob(container, blob string, length int64, pre ...Precond) (BlobInfo, error)
	GetServiceProperties() ServiceProperties
	SetServiceProperties(sp ServiceProperties) error
	LeaseBlob(container, blob string, req LeaseRequest) (LeaseResult, error)

	SetBlobTags(container, blob, snapshot string, tags map[string]string, pre ...Precond) error
	GetBlobTags(container, blob, snapshot string, pre ...Precond) (map[string]string, error)
	FindBlobsByTags(container string, opts FindBlobsOptions) (FindBlobsPage, error)

	PutBlock(container, blob, blockID string, data []byte, pre ...Precond) error
	CommitBlockList(container, blob string, refs []BlockRef, attrs BlobAttrs, pre ...Precond) (BlobInfo, error)
	GetBlockList(container, blob, snapshot, listType string, pre ...Precond) (BlockList, error)

	// Reset clears all in-memory state. Used by the
	// POST /_gopherstack/reset endpoint for CI pipelines and rapid local development.
	Reset()
}
