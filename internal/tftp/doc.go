// Package tftp embeds a constrained UDP server so modems can push PNM blobs to
// the toolkit without depending on external infrastructure. The server accepts
// uploads only for filenames of pending captures (registered with ExpectPNMFile
// before the trigger SET) and returns the bytes from its in-memory buffer. The
// waiter returns a timeout if the transfer takes too long. FetchPNMFile also
// supports the local and http methods, where an external TFTP server receives
// the upload.
package tftp
