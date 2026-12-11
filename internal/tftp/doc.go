// Package tftp embeds a constrained UDP server so modems can push PNM blobs to
// the toolkit without depending on external infrastructure. The server accepts
// uploads for filenames with an active waiter and returns the bytes from its
// in-memory buffer. The waiter returns a timeout if the transfer takes too long.
package tftp
