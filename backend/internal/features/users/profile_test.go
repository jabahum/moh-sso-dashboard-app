package users

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/http/apierror"
	models "github.com/moh-sso-dashboard/internal/model"
)

type profileRepository struct {
	Repository
	stored  models.User
	created *models.User
	updated *models.User
	invites int
}

func (r *profileRepository) SendUserOnboardingEmail(context.Context, string) error {
	r.invites++
	return nil
}

func (r *profileRepository) CreateUser(user *models.User) (string, error) {
	copy := *user
	r.created = &copy
	return uuid.NewString(), nil
}

func (r *profileRepository) GetUserByID(id uuid.UUID) (*models.User, error) {
	user := r.stored
	user.ID = id.String()
	return &user, nil
}

func (r *profileRepository) UpdateUser(user *models.User) error {
	copy := *user
	r.updated = &copy
	return nil
}

func TestCreateUserNormalisesContactAndWorkDetails(t *testing.T) {
	repo := &profileRepository{}
	service := NewService(repo, nil)
	_, _, err := service.CreateUserAndInvite(context.Background(), CreateUserRequest{
		Username:     "ada",
		Email:        "ada@example.org",
		PhoneNumber:  "0772 123 456",
		JobTitle:     "  District   Biostatistician ",
		Organisation: "Masaka DHO",
	}, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if repo.created.PhoneNumber != "+256772123456" || repo.created.JobTitle != "District Biostatistician" || repo.created.Organisation != "Masaka DHO" {
		t.Fatalf("created = %+v", repo.created)
	}
}

func TestCreateUserRejectsBadDetailsAsValidationErrors(t *testing.T) {
	service := NewService(&profileRepository{}, nil)
	for name, req := range map[string]CreateUserRequest{
		"phone":        {PhoneNumber: "12"},
		"long title":   {JobTitle: strings.Repeat("a", 101)},
		"control char": {Organisation: "MoH\u0007"},
	} {
		req.Username, req.Email = "ada", "ada@example.org"
		_, _, err := service.CreateUserAndInvite(context.Background(), req, uuid.New())
		var apiErr *apierror.APIError
		if !errors.As(err, &apiErr) || apiErr.HTTPStatus != http.StatusBadRequest {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
}

func TestUpdateUserKeepsOmittedDetailsAndClearsEmptyOnes(t *testing.T) {
	repo := &profileRepository{stored: models.User{
		Username: "ada", Email: "ada@example.org",
		PhoneNumber: "+256772123456", JobTitle: "Biostatistician", Organisation: "Masaka DHO",
	}}
	service := NewService(repo, nil)
	empty, title := "", "Data Manager"
	if _, _, err := service.UpdateUserAndInvite(context.Background(), UpdateUserRequest{
		ID:           uuid.NewString(),
		JobTitle:     &title,
		Organisation: &empty,
	}, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if repo.updated.PhoneNumber != "+256772123456" || repo.updated.JobTitle != "Data Manager" || repo.updated.Organisation != "" {
		t.Fatalf("updated = %+v", repo.updated)
	}
}
