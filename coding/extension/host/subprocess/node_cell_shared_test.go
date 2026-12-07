package subprocess

import "testing"

func TestFactoryAdmissionCarriesTheGroupOnlyWhenSet(t *testing.T) {
	plain, err := factoryAdmission{Name: "ext", Socket: "/s", ReloadPass: 2}.line()
	if err != nil {
		t.Fatal(err)
	}
	if want := "admit\text\t/s\t\t\t2\n"; plain != want {
		t.Errorf("line without a group = %q, want %q", plain, want)
	}
	grouped, err := factoryAdmission{Name: "ext", Socket: "/s", ReloadPass: 2, Group: "g7"}.line()
	if err != nil {
		t.Fatal(err)
	}
	if want := "admit\text\t/s\t\t\t2\tg7\n"; grouped != want {
		t.Errorf("line with a group = %q, want %q", grouped, want)
	}
}
