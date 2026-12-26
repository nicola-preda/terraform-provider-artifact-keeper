package client

import (
	"context"
	"net/http"
	"net/url"
)

type addVirtualMemberRequest struct {
	MemberKey string `json:"member_key"`
	Priority  *int64 `json:"priority,omitempty"`
}

// AddVirtualMember adds one member to a virtual repository. Without a priority
// the server appends it after the current members. Adding an existing member
// is refused
func (c *Client) AddVirtualMember(ctx context.Context, key, memberKey string, priority *int64) (*VirtualMember, error) {
	var out VirtualMember
	body := addVirtualMemberRequest{MemberKey: memberKey, Priority: priority}
	if err := c.do(ctx, http.MethodPost, "/repositories/"+url.PathEscape(key)+"/members", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RemoveVirtualMember removes one member, the others keep their priority
func (c *Client) RemoveVirtualMember(ctx context.Context, key, memberKey string) error {
	return c.do(ctx, http.MethodDelete, "/repositories/"+url.PathEscape(key)+"/members/"+url.PathEscape(memberKey), nil, nil)
}

// GetVirtualMember finds one member of a virtual repository, a 404 APIError
// when the member is gone
func (c *Client) GetVirtualMember(ctx context.Context, key, memberKey string) (*VirtualMember, error) {
	members, err := c.GetVirtualMembers(ctx, key)
	if err != nil {
		return nil, err
	}
	for _, m := range members {
		if m.MemberRepoKey == memberKey {
			return &m, nil
		}
	}
	return nil, &APIError{StatusCode: http.StatusNotFound, Message: "member " + memberKey + " not in " + key}
}
