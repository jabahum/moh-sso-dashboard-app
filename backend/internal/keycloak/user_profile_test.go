package keycloak

import (
	"reflect"
	"testing"

	"github.com/moh-sso-dashboard/internal/model"
)

func TestProfileAttributesRoundTripAndKeepOthers(t *testing.T) {
	current := map[string][]string{"created_by": {"admin"}, AttributeJobTitle: {"Old title"}}
	got := SetProfileAttributes(current, &model.User{PhoneNumber: "+256772123456", Organisation: " Masaka DHO "})
	want := map[string][]string{
		"created_by":          {"admin"},
		AttributePhoneNumber:  {"+256772123456"},
		AttributeOrganisation: {"Masaka DHO"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("attributes = %v", got)
	}
	if _, ok := current[AttributePhoneNumber]; ok {
		t.Fatal("input map was modified")
	}
	phone, title, org := ProfileFromAttributes(got)
	if phone != "+256772123456" || title != "" || org != "Masaka DHO" {
		t.Fatalf("read back %q %q %q", phone, title, org)
	}
}
