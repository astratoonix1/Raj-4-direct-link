package main

import (
	"context"
	"testing"
)

type fStore struct{}

func (fStore) LoadAll(ctx context.Context) ([]*TitleDoc, []*FileDoc, error) { return nil, nil, nil }
func (fStore) SaveTitle(ctx context.Context, t *TitleDoc) error             { return nil }
func (fStore) SaveFile(ctx context.Context, f *FileDoc) error               { return nil }
func (fStore) DeleteFile(ctx context.Context, id int) error                 { return nil }
func (fStore) DeleteTitle(ctx context.Context, key string) error            { return nil }
func (fStore) AddViews(ctx context.Context, key string, n int) error        { return nil }

func TestOtherFolders(t *testing.T) {
	ctx := context.Background()
	cat, err := NewCatalog(ctx, fStore{})
	if err != nil {
		t.Fatal(err)
	}
	p := NewPipeline(cat, &TMDB{}) // TMDB off => sab "Other"
	names := []string{
		"Pushpa.The.Rise.2021.480p.WEBRip.x264.mkv",
		"Pushpa.The.Rise.2021.1080p.BluRay.x264.mkv",
		"Pushpa.The.Rise.2021.720p.Hindi.mkv",
		"Dhurandhar.2025.720p.HDRip.mkv",
		"Dhurandhar.2025.1080p.WEB-DL.mkv",
		"Kantara.Chapter.1.2025.1080p.mkv",
	}
	for i, n := range names {
		id := 100 + i
		if err := cat.AddFile(ctx, &FileDoc{ID: id, Name: n, Size: 1 << 30}); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Process(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	fs := cat.OtherFolders()
	if len(fs) != 3 {
		t.Fatalf("3 alag folder chahiye, mile %d: %+v", len(fs), fs)
	}
	sizes := map[int]int{}
	for _, f := range fs {
		sizes[len(f.IDs)]++
	}
	if sizes[3] != 1 || sizes[2] != 1 || sizes[1] != 1 {
		t.Fatalf("folder sizes galat: %+v", fs)
	}
	// har folder alag title; kisi bhi file id se wahi folder milta hai
	fo, ok := cat.folderOf(100)
	if !ok || len(fo.IDs) != 3 || fo.Key == "" {
		t.Fatalf("folderOf: %+v", fo)
	}
	fo2, _ := cat.folderOf(103)
	if fo2.Key == fo.Key {
		t.Fatal("alag movies mix ho gayi")
	}
	// naya sabse upar
	if fs[0].IDs[0] != 105 {
		t.Fatalf("naya folder pehle chahiye: %+v", fs[0])
	}
	// text + keyboard render
	txt, kb := (&App{cat: cat}).renderFolders(0)
	if kb == nil || txt == "" {
		t.Fatal("render")
	}
}
