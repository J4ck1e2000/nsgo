//go:build !linux || android

package microphone

// hasDevice says the system lists an input with id, for a recording to fail on an unknown one before it asks for permission.
func hasDevice(id string) bool { return containsDevice(systemDevices(), id) }
