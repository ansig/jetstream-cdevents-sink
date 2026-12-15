package translator

import (
	"testing"

	cdevents "github.com/cdevents/sdk-go/pkg/api"
	"github.com/stretchr/testify/require"
)

func TestGiteaDispatchesWebhookEventTypes(t *testing.T) {
	tests := []struct {
		eventType string
		payload   string
		wantType  cdevents.CDEventType
	}{
		{
			eventType: "push",
			payload:   `{"after":"sha","total_commits":1,"repository":{"full_name":"owner/repo","html_url":"https://git.example.com/owner/repo"}}`,
			wantType:  cdevents.ChangeMergedEventTypeV0_2_0,
		},
		{
			eventType: "pull_request",
			payload:   `{"action":"opened","pull_request":{"id":3,"title":"feature"},"repository":{"full_name":"owner/repo","html_url":"https://git.example.com/owner/repo"}}`,
			wantType:  cdevents.ChangeCreatedEventTypeV0_3_0,
		},
		{
			eventType: "create",
			payload:   `{"ref":"main","ref_type":"branch","repository":{"full_name":"owner/repo","html_url":"https://git.example.com/owner/repo"}}`,
			wantType:  cdevents.BranchCreatedEventTypeV0_2_0,
		},
		{
			eventType: "delete",
			payload:   `{"ref":"main","ref_type":"branch","repository":{"full_name":"owner/repo","html_url":"https://git.example.com/owner/repo"}}`,
			wantType:  cdevents.BranchDeletedEventTypeV0_2_0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.eventType, func(t *testing.T) {
			event, err := (&Gitea{EventType: tc.eventType}).Parse([]byte(tc.payload))
			require.NoError(t, err)
			require.Equal(t, tc.wantType, event.GetType())
		})
	}
}

func TestGiteaRejectsUnsupportedWebhookEventType(t *testing.T) {
	_, err := (&Gitea{EventType: "issues"}).Parse([]byte(`{}`))
	require.ErrorIs(t, err, ErrUnsupportedGiteaEvent)
}
