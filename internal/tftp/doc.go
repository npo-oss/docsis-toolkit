// Package tftp embeds a constrained UDP server so modems can push PNM blobs to
// the toolkit without depending on external infrastructure. The server only
// honours filenames that handlers pre-register, which means unexpected uploads
// are rejected early and the disk is never touched. Data lands in a SafeBuffer
// instead of temporary files so downstream parsers can work with memory slices
// and the process can enforce strict size limits. Blocking waits wrap the buffer
// with timeouts to protect the API from hanging requests when a modem fails to
// complete its transfer.
package tftp
