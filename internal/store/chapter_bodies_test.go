package store

import "testing"

func TestStore_ListChapterBodiesLoadsSourceAndTranslation(t *testing.T) {
	s := newTestStore(t)
	bookID := seedBook(t, s)
	chapters, err := s.ListChapters(bookID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetChapterDone(chapters[0].ID, "<p>Um traduzido</p>"); err != nil {
		t.Fatal(err)
	}

	bodies, err := s.ListChapterBodies(bookID)
	if err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 3 {
		t.Fatalf("len = %d, want 3", len(bodies))
	}
	if bodies[0].SourceText != "<p>One</p>" {
		t.Errorf("source[0] = %q", bodies[0].SourceText)
	}
	if bodies[0].TranslatedText != "<p>Um traduzido</p>" {
		t.Errorf("translated[0] = %q", bodies[0].TranslatedText)
	}
	if bodies[0].Status != "done" || bodies[0].Title != "Um" || bodies[0].Position != 1 {
		t.Errorf("meta[0] = %+v", bodies[0])
	}
	if bodies[1].SourceText != "<p>Two</p>" || bodies[1].TranslatedText != "" {
		t.Errorf("pending = %+v", bodies[1])
	}

	listed, err := s.ListChapters(bookID)
	if err != nil {
		t.Fatal(err)
	}
	if listed[0].SourceText != "" {
		t.Error("ListChapters passou a carregar os corpos")
	}
}
