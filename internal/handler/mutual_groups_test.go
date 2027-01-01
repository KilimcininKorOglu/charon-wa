package handler

import (
	"fmt"
	"slices"
	"testing"

	"go.mau.fi/whatsmeow/types"
)

// An account in many groups gets its answer at once, because the joined groups
// already carry their members. WhatsApp names a member by phone number or by LID.
func TestMutualGroupsNeedNoRequestForEachGroup(t *testing.T) {
	contact, lid := types.NewJID("919000000000", types.DefaultUserServer), types.NewJID("555", types.HiddenUserServer)
	other := types.NewJID("919000000001", types.DefaultUserServer)
	group := func(name string, members ...types.GroupParticipant) *types.GroupInfo {
		return &types.GroupInfo{GroupName: types.GroupName{Name: name}, Participants: members}
	}
	groups := []*types.GroupInfo{
		group("by phone", types.GroupParticipant{JID: other}, types.GroupParticipant{JID: contact}),
		group("without the contact", types.GroupParticipant{JID: other}),
		group("by LID and phone", types.GroupParticipant{JID: lid, PhoneNumber: contact}),
		group("by LID only", types.GroupParticipant{JID: lid}),
		// A LID can have the digits of a phone number of another person.
		group("same digits", types.GroupParticipant{JID: types.NewJID(contact.User, types.HiddenUserServer)}),
	}
	for i := range 2000 {
		groups = append(groups, group(fmt.Sprintf("other %d", i), types.GroupParticipant{JID: other}))
	}

	for name, tc := range map[string]struct {
		contact, lid types.JID
		want         []string
	}{
		"known LID":      {contact, lid, []string{"by phone", "by LID and phone", "by LID only"}},
		"unknown LID":    {contact, types.JID{}, []string{"by phone", "by LID and phone"}},
		"asked by LID":   {lid, types.JID{}, []string{"by LID and phone", "by LID only"}},
		"in no group":    {types.NewJID("919000000002", types.DefaultUserServer), types.JID{}, []string{}},
		"empty identity": {types.JID{}, types.JID{}, []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := collectMutualGroups(groups, tc.contact, tc.lid); got == nil || !slices.Equal(got, tc.want) {
				t.Errorf("groups = %q, want %q", got, tc.want)
			}
		})
	}
}
