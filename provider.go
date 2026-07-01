package shippingproviders

// Provider is the minimal contract shared by all shipping providers.
// Each provider package extends this with typed request structs and methods.
type Provider interface {
	Name() Name
}