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
)

type Reason string

const (
	Unreachable    Reason = "unreachable"
	Denied         Reason = "denied"
	BucketNotFound Reason = "bucket"
	Rejected       Reason = "rejected"
	SecretUnusable Reason = "secret"
	Internal       Reason = "internal"
)

func ReasonOf(err error) Reason {
	switch {
	case errors.Is(err, ErrUnreachable):
		return Unreachable
	case errors.Is(err, ErrDenied):
		return Denied
	case errors.Is(err, ErrBucketNotFound):
		return BucketNotFound
	case errors.Is(err, ErrRejected):
		return Rejected
	case errors.Is(err, ErrSecretUnusable):
		return SecretUnusable
	default:
		return Internal
	}
}
