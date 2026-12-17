package proxy

import (
	"context"
	"io"

	"github.com/distribution/distribution/v3"
	"github.com/distribution/distribution/v3/internal/dcontext"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
)

// proxyTagService supports local and remote lookup of tags.
type proxyTagService struct {
	localTags      distribution.TagService
	remoteTags     distribution.TagService
	authChallenger authChallenger
}

var _ distribution.TagService = proxyTagService{}

// Get attempts to get the most recent digest for the tag by checking the remote
// tag service first and then caching it locally.  If the remote is unavailable
// the local association is returned
func (pt proxyTagService) Get(ctx context.Context, tag string) (v1.Descriptor, error) {
	err := pt.authChallenger.tryEstablishChallenges(ctx)
	if err == nil {
		desc, err := pt.remoteTags.Get(ctx, tag)
		if err == nil {
			pt.cacheTag(ctx, tag, desc)
			return desc, nil
		}
	}

	desc, err := pt.localTags.Get(ctx, tag)
	if err != nil {
		return v1.Descriptor{}, err
	}
	return desc, nil
}

func (pt proxyTagService) cacheTag(ctx context.Context, tag string, desc v1.Descriptor) {
	// Object stores rate-limit writes to one object, and every client resolving the tag would
	// rewrite the same links at once: write only when the tag moved.
	if local, err := pt.localTags.Get(ctx, tag); err == nil && local.Digest == desc.Digest {
		return
	}
	// The cached tag only serves when the remote is unreachable, so a failed write is not fatal.
	if err := pt.localTags.Tag(ctx, tag, desc); err != nil {
		dcontext.GetLogger(ctx).WithError(err).Warnf("failed to cache tag %s", tag)
	}
}

func (pt proxyTagService) Tag(ctx context.Context, tag string, desc v1.Descriptor) error {
	return distribution.ErrUnsupported
}

func (pt proxyTagService) Untag(ctx context.Context, tag string) error {
	err := pt.localTags.Untag(ctx, tag)
	if err != nil {
		return err
	}
	return nil
}

func (pt proxyTagService) All(ctx context.Context) ([]string, error) {
	err := pt.authChallenger.tryEstablishChallenges(ctx)
	if err == nil {
		tags, err := pt.remoteTags.All(ctx)
		if err == nil {
			return tags, err
		}
	}
	return pt.localTags.All(ctx)
}

func (pt proxyTagService) Lookup(ctx context.Context, digest v1.Descriptor) ([]string, error) {
	return []string{}, distribution.ErrUnsupported
}

func (pt proxyTagService) List(ctx context.Context, limit int, last string) ([]string, error) {
	err := pt.authChallenger.tryEstablishChallenges(ctx)
	if err == nil {
		tags, err := pt.remoteTags.List(ctx, limit, last)
		if err == nil || err == io.EOF {
			return tags, err
		}
	}
	return pt.localTags.List(ctx, limit, last)
}
