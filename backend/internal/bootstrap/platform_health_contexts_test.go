package bootstrap

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	healthcontextfeature "github.com/moh-sso-dashboard/internal/features/health_context"
	platformfeature "github.com/moh-sso-dashboard/internal/features/platform"
)

type fakeContextService struct {
	contexts    []healthcontextfeature.EffectiveContext
	aliases     map[uuid.UUID][]healthcontextfeature.Alias
	byAlias     map[string]healthcontextfeature.Node
	explanation healthcontextfeature.AccessExplanation
	explained   uuid.UUID
}

func (f *fakeContextService) ListEffectiveContexts(context.Context, string) ([]healthcontextfeature.EffectiveContext, error) {
	return f.contexts, nil
}
func (f *fakeContextService) ListAliases(_ context.Context, id uuid.UUID) ([]healthcontextfeature.Alias, error) {
	return f.aliases[id], nil
}
func (f *fakeContextService) ResolveAlias(_ context.Context, namespace, externalID string) (healthcontextfeature.Node, error) {
	node, ok := f.byAlias[namespace+"/"+externalID]
	if !ok {
		return healthcontextfeature.Node{}, healthcontextfeature.ErrNotFound
	}
	return node, nil
}
func (f *fakeContextService) ExplainAccess(_ context.Context, _ string, id uuid.UUID) (healthcontextfeature.AccessExplanation, error) {
	f.explained = id
	return f.explanation, nil
}

func TestPlatformHealthContextsListWorkAreasWithTheirOutsideIDs(t *testing.T) {
	kampala, retired := uuid.New(), uuid.New()
	service := &fakeContextService{
		contexts: []healthcontextfeature.EffectiveContext{
			{Node: healthcontextfeature.Node{ID: kampala, Code: "KLA", Name: "Kampala", ContextType: healthcontextfeature.ContextDistrict, Enabled: true},
				ScopeMode: healthcontextfeature.ScopeNodeAndDescendants, IsDefault: true, IsActive: true},
			{Node: healthcontextfeature.Node{ID: retired, Code: "OLD", Name: "Retired", ContextType: healthcontextfeature.ContextFacility, Enabled: false}},
		},
		aliases: map[uuid.UUID][]healthcontextfeature.Alias{kampala: {{Namespace: "dhis2", ExternalID: "aXmBzv61LbM"}}},
	}
	got, err := platformHealthContexts{service: service}.UserContexts(context.Background(), "u")
	if err != nil || len(got) != 1 {
		t.Fatalf("contexts: %+v %v", got, err)
	}
	if got[0].ID != kampala.String() || got[0].Type != "DISTRICT" || got[0].ScopeMode != "NODE_AND_DESCENDANTS" || !got[0].IsActive ||
		len(got[0].Aliases) != 1 || got[0].Aliases[0].Namespace != "dhis2" {
		t.Fatalf("work area: %+v", got[0])
	}
	if platformHealthContextResolver(nil) != nil {
		t.Fatal("no health context service must leave the resolver unset")
	}
}

func TestPlatformHealthContextsCheckByOutsideID(t *testing.T) {
	facility, district := uuid.New(), uuid.New()
	service := &fakeContextService{
		byAlias: map[string]healthcontextfeature.Node{"dhis2/XYZ": {ID: facility}},
		explanation: healthcontextfeature.AccessExplanation{Allowed: true,
			RequestedContext:  healthcontextfeature.Node{ID: facility, Name: "Mulago NRH", ContextType: healthcontextfeature.ContextFacility},
			AssignmentContext: &healthcontextfeature.Node{ID: district, Name: "Kampala", ContextType: healthcontextfeature.ContextDistrict},
			ScopeMode:         healthcontextfeature.ScopeNodeAndDescendants},
	}
	p := platformHealthContexts{service: service}
	got, err := p.CheckContext(context.Background(), "u", "", "dhis2", "XYZ")
	if err != nil || !got.Allowed || service.explained != facility || got.Context.Type != "FACILITY" ||
		got.GrantedBy == nil || got.GrantedBy.ID != district.String() || got.ScopeMode != "NODE_AND_DESCENDANTS" || got.Reason != "" {
		t.Fatalf("allowed: %+v %v", got, err)
	}

	service.explanation = healthcontextfeature.AccessExplanation{RequestedContext: healthcontextfeature.Node{ID: facility}}
	got, err = p.CheckContext(context.Background(), "u", facility.String(), "", "")
	if err != nil || got.Allowed || got.GrantedBy != nil || got.Reason == "" {
		t.Fatalf("refused: %+v %v", got, err)
	}
	if _, err := p.CheckContext(context.Background(), "u", "", "dhis2", "missing"); !errors.Is(err, platformfeature.ErrContextNotFound) {
		t.Fatalf("unknown alias: %v", err)
	}
}
