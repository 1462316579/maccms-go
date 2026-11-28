package service

// SyncEmbeddedResources is now a no-op since resources are served directly
// from the embedded filesystem. This function is kept for compatibility.
func SyncEmbeddedResources() error {
	// Resources are now served directly from the embedded filesystem
	// No extraction to disk is needed
	return nil
}
