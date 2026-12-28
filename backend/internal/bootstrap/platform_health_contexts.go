package bootstrap

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	healthcontextfeature "github.com/moh-sso-dashboard/internal/features/health_context"
	platformfeature "github.com/moh-sso-dashboard/internal/features/platform"
)

// healthContextService is what the platform API reads from health contexts.
type healthContextService interface {
	ListEffectiveContexts(ctx context.Context, userID string) ([]healthcontextfeature.EffectiveContext, error)
	ListAliases(ctx context.Context, contextID uuid.UUID) ([]healthcontextfeature.Alias, error)
	ResolveAlias(ctx context.Context, namespace string, externalID string) (healthcontextfeature.Node, error)
	ExplainAccess(ctx context.Context, userID string, requestedID uuid.UUID) (healthcontextfeature.AccessExplanation, error)
}

// platformHealthContexts gives connected applications people's work areas, so
// they can scope each person's data the way the portal does.
type platformHealthContexts struct{ service healthContextService }

func platformHealthContextResolver(service *healthcontextfeature.Service) platformfeature.HealthContextResolver {
	if service == nil {
		return nil
	}
	return platformHealthContexts{service: service}
}

func (p platformHealthContexts) UserContexts(ctx context.Context, userID string) ([]platformfeature.HealthContext, error) {
	contexts, err := p.service.ListEffectiveContexts(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]platformfeature.HealthContext, 0, len(contexts))
	for _, item := range contexts {
		if !item.Enabled {
			continue
		}
		aliases, err := p.service.ListAliases(ctx, item.ID)
		if err != nil {
			return nil, err
		}
		area := platformfeature.HealthContext{
			ID: item.ID.String(), Code: item.Code, Name: item.Name, Type: string(item.ContextType),
			ScopeMode: string(item.ScopeMode), IsDefault: item.IsDefault, IsActive: item.IsActive,
			Aliases: make([]platformfeature.ContextAlias, 0, len(aliases)),
		}
		for _, alias := range aliases {
			area.Aliases = append(area.Aliases, platformfeature.ContextAlias{Namespace: alias.Namespace, ExternalID: alias.ExternalID})
		}
		out = append(out, area)
	}
	return out, nil
}

func (p platformHealthContexts) CheckContext(ctx context.Context, userID, contextID, namespace, externalID string) (platformfeature.ContextCheck, error) {
	var id uuid.UUID
	if strings.TrimSpace(contextID) != "" {
		parsed, err := uuid.Parse(contextID)
		if err != nil {
			return platformfeature.ContextCheck{}, platformfeature.ErrInvalid
		}
		id = parsed
	} else {
		node, err := p.service.ResolveAlias(ctx, namespace, externalID)
		if err != nil {
			return platformfeature.ContextCheck{}, healthContextError(err)
		}
		id = node.ID
	}
	explanation, err := p.service.ExplainAccess(ctx, userID, id)
	if err != nil {
		return platformfeature.ContextCheck{}, healthContextError(err)
	}
	result := platformfeature.ContextCheck{Allowed: explanation.Allowed, Context: contextRef(explanation.RequestedContext)}
	if explanation.Allowed && explanation.AssignmentContext != nil {
		granted := contextRef(*explanation.AssignmentContext)
		result.GrantedBy, result.ScopeMode = &granted, string(explanation.ScopeMode)
	} else {
		result.Reason = explanation.Reason
		if result.Reason == "" {
			result.Reason = "outside the person's work areas"
		}
	}
	return result, nil
}

func contextRef(node healthcontextfeature.Node) platformfeature.ContextRef {
	return platformfeature.ContextRef{ID: node.ID.String(), Code: node.Code, Name: node.Name, Type: string(node.ContextType)}
}

func healthContextError(err error) error {
	switch {
	case errors.Is(err, healthcontextfeature.ErrNotFound):
		return platformfeature.ErrContextNotFound
	case errors.Is(err, healthcontextfeature.ErrInvalidInput):
		return platformfeature.ErrInvalid
	}
	return err
}
