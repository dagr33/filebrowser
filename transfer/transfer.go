// Package transfer records the files users send directly to each other.
package transfer

// File is a file or directory delivered to the recipient.
type File struct {
	Name string `json:"name"`
	// Path is where the file landed, relative to the recipient's scope.
	Path  string `json:"path"`
	Size  int64  `json:"size"`
	IsDir bool   `json:"isDir"`
}

// Transfer is a message, carrying one or more files, sent by a user to another.
type Transfer struct {
	ID     uint `json:"id" storm:"id,increment"`
	FromID uint `json:"fromID"`
	// From is the sender's username at the time of sending, so that the message
	// stays readable after the sender is renamed or deleted.
	From    string `json:"from"`
	ToID    uint   `json:"toID" storm:"index"`
	Message string `json:"message"`
	Files   []File `json:"files"`
	Created int64  `json:"created"`
	Read    bool   `json:"read"`
}
