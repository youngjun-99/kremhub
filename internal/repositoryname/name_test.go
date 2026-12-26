package repositoryname

import (
	"reflect"
	"testing"
)

func TestNormalizeList(t *testing.T) {
	got, err := NormalizeList([]string{" org/team/image ", "org/team/image", "other.image"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"org/team/image", "other.image"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NormalizeList = %#v, want %#v", got, want)
	}
}

func TestNormalizeRejectsNonExactRepositoryScopes(t *testing.T) {
	for _, name := range []string{"", "Org/image", "org/*", "org/image:tag"} {
		if _, err := Normalize(name); err == nil {
			t.Fatalf("Normalize(%q) succeeded", name)
		}
	}
}
