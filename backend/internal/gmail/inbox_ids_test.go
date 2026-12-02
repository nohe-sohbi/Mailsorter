package gmail

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"testing"
	"time"

	gmailapi "google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
)

// pagedInbox serves messages.list one page at a time, the way Gmail cuts a
// large inbox, and can fail one page.
type pagedInbox struct {
	pages    [][]string
	failPage int // 1-based; 0 never fails
	queries  []string
}

func (p *pagedInbox) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	p.queries = append(p.queries, r.URL.Query().Get("q"))
	page := 0
	if tok := r.URL.Query().Get("pageToken"); tok != "" {
		fmt.Sscanf(tok, "page-%d", &page)
	}
	if p.failPage == page+1 {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"error":{"code":403,"message":"fake failure"}}`)
		return
	}
	resp := &gmailapi.ListMessagesResponse{}
	for _, id := range p.pages[page] {
		resp.Messages = append(resp.Messages, &gmailapi.Message{Id: id})
	}
	if page+1 < len(p.pages) {
		resp.NextPageToken = fmt.Sprintf("page-%d", page+1)
	}
	json.NewEncoder(w).Encode(resp)
}

func newPagedService(t *testing.T, fake *pagedInbox) (*Service, *gmailapi.Service) {
	t.Helper()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	client, err := gmailapi.NewService(context.Background(),
		option.WithHTTPClient(srv.Client()),
		option.WithEndpoint(srv.URL+"/"))
	if err != nil {
		t.Fatalf("build fake gmail client: %v", err)
	}
	s := NewService("id", "secret", "https://example.test/callback")
	s.retry.sleep = func(time.Duration) {}
	return s, client
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Every page is read, and only the inbox is asked.
func TestInboxIDsReadsEveryPage(t *testing.T) {
	fake := &pagedInbox{pages: [][]string{{"a", "b"}, {"c"}, {"d", "e"}}}
	s, client := newPagedService(t, fake)

	got, err := s.InboxIDs(context.Background(), client)
	if err != nil {
		t.Fatalf("InboxIDs() error = %v", err)
	}
	if want := []string{"a", "b", "c", "d", "e"}; !reflect.DeepEqual(sortedKeys(got), want) {
		t.Errorf("InboxIDs() = %v, want %v", sortedKeys(got), want)
	}
	for _, q := range fake.queries {
		if q != "in:inbox" {
			t.Errorf("InboxIDs() asked q=%q, want %q", q, "in:inbox")
		}
	}
}

// A page that fails fails the whole list: the ids of the pages read so far
// would read every other mail of the inbox as gone.
func TestInboxIDsFailsWhole(t *testing.T) {
	fake := &pagedInbox{pages: [][]string{{"a"}, {"b"}, {"c"}}, failPage: 2}
	s, client := newPagedService(t, fake)

	got, err := s.InboxIDs(context.Background(), client)
	if err == nil {
		t.Fatalf("InboxIDs() = %v, nil; want an error when a page fails", sortedKeys(got))
	}
	if got != nil {
		t.Errorf("InboxIDs() returned %v with its error, want nil", sortedKeys(got))
	}
}

// An inbox past inboxListPages is refused rather than cut.
func TestInboxIDsRefusesAnInboxTooLong(t *testing.T) {
	pages := make([][]string, inboxListPages+1)
	for i := range pages {
		pages[i] = []string{fmt.Sprintf("m%d", i)}
	}
	s, client := newPagedService(t, &pagedInbox{pages: pages})

	if got, err := s.InboxIDs(context.Background(), client); err == nil {
		t.Fatalf("InboxIDs() on %d pages = %d ids, nil; want an error", len(pages), len(got))
	}
}
