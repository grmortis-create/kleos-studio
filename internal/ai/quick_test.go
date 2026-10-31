package ai

import (
	"strings"
	"testing"

	"kleos/internal/model"
)

func TestBuildQuickPromptWithTaste(t *testing.T) {
	in := greekFixture()
	in.Task = model.TaskQuick
	in.Taste = "Titles it picked (newest first):\n- \"ΤΟ ΜΥΣΤΙΚΟ\" (curiosity) - over \"Συνταγή για κοτόπουλο\"\n"
	_, p := mustBuild(t, in, false)
	assertContains(t, p, "One-click check", "3 title options and 3 complete description options", `"descriptions"`,
		"What this agency picked before", "ΤΟ ΜΥΣΤΙΚΟ", "TAG RULES", "DESCRIPTION RULES")
	assertNotContains(t, p, "THUMBNAIL CONCEPT RULES")

	// Tags do not get the taste section.
	in.Task = model.TaskTags
	_, p = mustBuild(t, in, false)
	assertNotContains(t, p, "What this agency picked before")
}

func TestParseQuick(t *testing.T) {
	in := greekFixture()
	in.Task = model.TaskQuick
	c, err := ParseTaskOutput(in, `{"titles":[{"text":"Τίτλος ένα","angle":"Curiosity","why":"x"},{"text":"Τίτλος δύο","angle":"list"},{"text":"Τίτλος τρία"},{"text":"Τίτλος τέσσερα"}],
		"descriptions":[{"text":"Περιγραφή με ιστορία.\nΔεύτερη γραμμή.","angle":"Story"},"Απλή περιγραφή χωρίς αντικείμενο.",{"text":"Τρίτη","angle":"benefit"}],
		"hashtags":["#ένα","#δύο"],"tags":["κοτόπουλο","συνταγή"]}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Titles) != 3 || c.Titles[0].Angle == "" {
		t.Fatalf("titles %+v", c.Titles)
	}
	if len(c.Descriptions) != 3 || c.Descriptions[0].Angle != "story" || !strings.Contains(c.Descriptions[1].Text, "Απλή περιγραφή") {
		t.Fatalf("descriptions %+v", c.Descriptions)
	}
	if c.Description != c.Descriptions[0].Text || len(c.Tags) != 2 {
		t.Fatalf("description %q tags %v", c.Description, c.Tags)
	}
	// A model that writes a single "description" still gives one option.
	c, err = ParseTaskOutput(in, `{"titles":[{"text":"Ένας"}],"description":"Μόνο μία περιγραφή."}`)
	if err != nil || len(c.Descriptions) != 1 {
		t.Fatalf("single description: %+v %v", c.Descriptions, err)
	}
}
