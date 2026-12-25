package backup

import "errors"

var (
	ErrNotFound         = errors.New("backup settings not found")
	ErrInvalidEndpoint  = errors.New("invalid backup endpoint")
	ErrInvalidRegion    = errors.New("invalid backup region")
	ErrInvalidBucket    = errors.New("invalid backup bucket")
	ErrInvalidFolder    = errors.New("invalid backup folder")
	ErrInvalidAccessKey = errors.New("invalid backup access key")
	ErrInvalidSecret    = errors.New("invalid backup secret")
	ErrInvalidFrequency = errors.New("invalid backup frequency")
	ErrSamePlace        = errors.New("the backup cannot go to the storage of the app")

	ErrUnreachable    = errors.New("the backup storage cannot be reached")
	ErrDenied         = errors.New("the backup storage denies the access")
	ErrBucketNotFound = errors.New("the backup bucket does not exist")
	ErrRejected       = errors.New("the backup storage rejects the request")
	ErrSecretUnusable = errors.New("the backup secret cannot be decrypted")

	ErrFileNotFound     = errors.New("the file is not in the backup storage")
	ErrCopyNotFound     = errors.New("copy not found")
	ErrInvalidCopy      = errors.New("the copy cannot be read")
	ErrNewerCopy        = errors.New("the copy was made by a newer version")
	ErrNotEmpty         = errors.New("the app already has data")
	ErrRecoveryNotFound = errors.New("recovery not found")
)

type Reason string

const (
	Unreachable    Reason = "unreachable"
	Denied         Reason = "denied"
	BucketNotFound Reason = "bucket"
	Rejected       Reason = "rejected"
	SecretUnusable Reason = "secret"
	Internal       Reason = "internal"
	NoSettings     Reason = "settings"
	CopyNotFound   Reason = "copy"
	InvalidCopy    Reason = "invalid"
	NewerCopy      Reason = "newer"
	NotEmpty       Reason = "not_empty"
)

var reasons = []struct {
	err    error
	reason Reason
}{
	{err: ErrUnreachable, reason: Unreachable},
	{err: ErrDenied, reason: Denied},
	{err: ErrBucketNotFound, reason: BucketNotFound},
	{err: ErrRejected, reason: Rejected},
	{err: ErrSecretUnusable, reason: SecretUnusable},
	{err: ErrNotFound, reason: NoSettings},
	{err: ErrFileNotFound, reason: CopyNotFound},
	{err: ErrCopyNotFound, reason: CopyNotFound},
	{err: ErrInvalidCopy, reason: InvalidCopy},
	{err: ErrNewerCopy, reason: NewerCopy},
	{err: ErrNotEmpty, reason: NotEmpty},
}

func ReasonOf(err error) Reason {
	for _, known := range reasons {
		if errors.Is(err, known.err) {
			return known.reason
		}
	}
	return Internal
}
