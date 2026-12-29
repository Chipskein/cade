package representation

import "testing"

func TestSupersedesPrefersTheLaterRevisionAndNeverDependsOnOrder(t *testing.T) {
	cases := map[string][2]Representation{
		"revision": {{Model: "a", Revision: 2, Content: "a"}, {Model: "b", Revision: 1, Content: "b"}},
		"model":    {{Model: "b", Revision: 1, Content: "a"}, {Model: "a", Revision: 1, Content: "b"}},
		"content":  {{Model: "a", Revision: 1, Content: "b"}, {Model: "a", Revision: 1, Content: "a"}},
	}
	for name, pair := range cases {
		if !pair[0].Supersedes(pair[1]) || pair[1].Supersedes(pair[0]) {
			t.Errorf("%s: expected %+v to replace %+v and not the other way", name, pair[0], pair[1])
		}
	}
	same := Representation{Model: "a", Content: "a"}
	if same.Supersedes(same) {
		t.Error("expected an equal text left alone")
	}
}
