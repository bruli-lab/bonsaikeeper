package backup

import (
	"net/url"
	"regexp"
	"strings"
)

const (
	DefaultRegion = "us-east-1"
	DefaultFolder = "bonsai-keeper"
	maxEndpoint   = 200
	maxFolder     = 100
	maxSecret     = 256
)

var (
	regionPattern    = regexp.MustCompile(`^[A-Za-z0-9-]{1,40}$`)
	bucketPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{1,61}[A-Za-z0-9]$`)
	folderPattern    = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*(/[A-Za-z0-9_-][A-Za-z0-9._-]*)*$`)
	accessKeyPattern = regexp.MustCompile(`^[[:graph:]]{1,128}$`)
	secretPattern    = regexp.MustCompile(`^[[:graph:]]+$`)
)

type Destination struct {
	Endpoint  string
	Region    string
	Bucket    string
	Folder    string
	AccessKey string
}

func NewDestination(in *Destination) (Destination, error) {
	d := Destination{
		Endpoint: strings.TrimRight(strings.TrimSpace(in.Endpoint), "/"), Region: strings.TrimSpace(in.Region), Bucket: strings.TrimSpace(in.Bucket),
		Folder: strings.Trim(strings.TrimSpace(in.Folder), "/"), AccessKey: strings.TrimSpace(in.AccessKey),
	}
	if d.Region == "" {
		d.Region = DefaultRegion
	}
	if d.Folder == "" {
		d.Folder = DefaultFolder
	}
	switch {
	case !validEndpoint(d.Endpoint):
		return Destination{}, ErrInvalidEndpoint
	case !regionPattern.MatchString(d.Region):
		return Destination{}, ErrInvalidRegion
	case !bucketPattern.MatchString(d.Bucket):
		return Destination{}, ErrInvalidBucket
	case len(d.Folder) > maxFolder || !folderPattern.MatchString(d.Folder):
		return Destination{}, ErrInvalidFolder
	case !accessKeyPattern.MatchString(d.AccessKey):
		return Destination{}, ErrInvalidAccessKey
	}
	return d, nil
}

func validEndpoint(value string) bool {
	if len(value) > maxEndpoint {
		return false
	}
	u, err := url.Parse(value)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && u.Path == "" && u.RawQuery == "" &&
		!u.ForceQuery && u.Fragment == ""
}

func (d *Destination) SamePlace(endpoint, bucket string) bool {
	return d.Bucket == bucket && strings.EqualFold(d.Endpoint, strings.TrimRight(endpoint, "/"))
}

func (d *Destination) sameFolder(other *Destination) bool {
	return d.SamePlace(other.Endpoint, other.Bucket) && d.Folder == other.Folder
}

type Secret struct{ value string }

func ParseSecret(value string) (Secret, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return Secret{}, nil
	}
	if len(value) > maxSecret || !secretPattern.MatchString(value) {
		return Secret{}, ErrInvalidSecret
	}
	return Secret{value: value}, nil
}

func (s Secret) Value() string { return s.value }

func (s Secret) IsZero() bool { return s.value == "" }

func (s Secret) String() string { return "[redacted]" }

func (s Secret) GoString() string { return s.String() }
