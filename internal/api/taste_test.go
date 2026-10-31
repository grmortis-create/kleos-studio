package api_test

import (
	"encoding/json"
	"strconv"
	"testing"

	"kleos/internal/model"
)

// The taste comes from what the agency applied from AI answers: the picked
// option and its angle, over the other options.
func TestTasteFromPicks(t *testing.T) {
	ts, svc := newServer(t)
	c := ts.Client()
	ctx := t.Context()
	cr := &model.Creator{ChannelID: "UCabcdefghijklmnopqrstuv", Title: "Test", Tracked: true}
	if err := svc.Store.SaveCreator(ctx, cr); err != nil {
		t.Fatal(err)
	}
	if err := svc.Store.SaveVideo(ctx, &model.Video{ID: "Taste000001", CreatorID: cr.ID, ChannelID: cr.ChannelID, Title: "Old"}); err != nil {
		t.Fatal(err)
	}

	// Nothing picked yet.
	_, body := call(t, c, "GET", ts.URL+"/api/ai/taste?creatorId="+strconv.FormatInt(cr.ID, 10), nil)
	var st struct {
		Picks       int            `json:"picks"`
		OwnPicks    int            `json:"ownPicks"`
		TitleAngles map[string]int `json:"titleAngles"`
		DescAngles  map[string]int `json:"descAngles"`
	}
	_ = json.Unmarshal(body, &st)
	if st.Picks != 0 {
		t.Fatalf("no picks yet: %s", body)
	}

	sg := model.Suggestion{Task: model.TaskQuick, VideoID: "Taste000001", CreatorID: cr.ID, Provider: "test", Status: model.SugDraft,
		Content: model.SuggestionContent{
			Titles:       []model.TitleIdea{{Text: "THE SECRET", Angle: "curiosity"}, {Text: "5 tips", Angle: "list"}, {Text: "How to", Angle: "how-to"}},
			Descriptions: []model.DescriptionIdea{{Text: "A story about the day we tried this.\nMore text here.", Angle: "story"}, {Text: "Benefit first.", Angle: "benefit"}},
		}}
	if err := svc.Store.SaveSuggestion(ctx, &sg); err != nil {
		t.Fatal(err)
	}
	for _, ch := range []model.Change{
		{VideoID: "Taste000001", CreatorID: cr.ID, Field: "title", OldValue: "Old", NewValue: "THE SECRET", SuggestionID: sg.ID, Published: true},
		{VideoID: "Taste000001", CreatorID: cr.ID, Field: "description", OldValue: "", NewValue: "A story about the day we tried this.\nMore text here.", SuggestionID: sg.ID, Published: true},
		{VideoID: "Taste000001", CreatorID: cr.ID, Field: "tags", NewValue: "a, b", SuggestionID: sg.ID}, // tags do not count
		{VideoID: "Taste000001", CreatorID: cr.ID, Field: "title", NewValue: "Typed by hand"},            // no AI answer
	} {
		ch := ch
		if err := svc.Store.AddChange(ctx, &ch); err != nil {
			t.Fatal(err)
		}
	}
	_, body = call(t, c, "GET", ts.URL+"/api/ai/taste?creatorId="+strconv.FormatInt(cr.ID, 10), nil)
	_ = json.Unmarshal(body, &st)
	if st.Picks != 2 || st.OwnPicks != 2 || st.TitleAngles["curiosity"] != 1 || st.DescAngles["story"] != 1 {
		t.Fatalf("taste %s", body)
	}
}
