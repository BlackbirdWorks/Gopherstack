package split

type instance struct {
	Endpoint string `xml:"Endpoint>Address,omitempty"`
	Name     string `xml:"Name"`
	Port     int    `xml:"Endpoint>Port"`
}
