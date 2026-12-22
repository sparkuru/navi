// Package childguard ties child processes to the lifetime of their parent.
// On Windows it uses a Job Object; elsewhere the platform's own mechanism
// (Pdeathsig) is already set by the caller, so the guard is a no-op.
package childguard

// Guard keeps child processes alive only while the parent holds it.
type Guard struct {
	handle uintptr
}
