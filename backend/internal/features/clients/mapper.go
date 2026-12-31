package clients

import (
	"strings"

	"github.com/moh-sso-dashboard/internal/config"
	"github.com/moh-sso-dashboard/internal/keycloak"
	"github.com/moh-sso-dashboard/internal/model"
)

// filterAccessibleClients leaves out technical clients. With seesAll every
// other client stays; otherwise only portal applications the caller holds an
// access role for.
func filterAccessibleClients(
	clients []model.Client,
	clientRoles map[string][]string,
	seesAll bool,
	adminClientID string,
) []model.Client {
	filtered := make([]model.Client, 0)

	for _, client := range clients {
		if isTechnicalClient(client.ClientID, adminClientID) {
			continue
		}

		if seesAll {
			filtered = append(filtered, client)
			continue
		}

		if !isPortalApplicationClient(client) {
			continue
		}

		configuredRoles := configuredClientAccessRoles(client)
		for _, role := range clientRoles[client.ClientID] {
			if configuredRoles[strings.TrimSpace(role)] {
				filtered = append(filtered, client)
				break
			}
		}
	}

	return filtered
}

func configuredClientAccessRoles(client model.Client) map[string]bool {
	roles := map[string]bool{client.ClientID + "_access": true}
	for _, role := range strings.Split(client.Attributes["portal.accessRoles"], ",") {
		if role = strings.TrimSpace(role); role != "" {
			roles[role] = true
		}
	}
	return roles
}

func isPortalApplicationClient(client model.Client) bool {
	if client.Attributes == nil {
		return false
	}
	return strings.EqualFold(client.Attributes["portal.system"], "true") ||
		strings.TrimSpace(client.Attributes["ui.home"]) != "" ||
		strings.TrimSpace(client.Attributes["ui.launchUrl"]) != ""
}

// isTechnicalClient: one of Keycloak's built-in clients, or the client the
// portal administers Keycloak with. Exact names only, so an application
// called accounts-mis or dhis2-admin is still listed.
func isTechnicalClient(clientID, adminClientID string) bool {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		return false
	}
	if adminClientID = strings.TrimSpace(adminClientID); adminClientID != "" && clientID == adminClientID {
		return true
	}
	return config.IsKeycloakBuiltInClient(clientID)
}

func toClientResponse(client *model.Client) ClientResponse {
	if client == nil {
		return ClientResponse{}
	}

	return ClientResponse{
		ID:                                 client.ID,
		ClientID:                           client.ClientID,
		Name:                               client.Name,
		Description:                        client.Description,
		RootURL:                            client.RootURL,
		BaseURL:                            client.BaseURL,
		AdminURL:                           client.AdminURL,
		SurrogateAuthRequired:              client.SurrogateAuthRequired,
		Enabled:                            client.Enabled,
		AlwaysDisplayInConsole:             client.AlwaysDisplayInConsole,
		ClientAuthenticatorType:            client.ClientAuthenticatorType,
		RedirectUris:                       client.RedirectUris,
		WebOrigins:                         client.WebOrigins,
		NotBefore:                          client.NotBefore,
		BearerOnly:                         client.BearerOnly,
		ConsentRequired:                    client.ConsentRequired,
		StandardFlow:                       client.StandardFlow,
		ImplicitFlow:                       client.ImplicitFlow,
		DirectAccess:                       client.DirectAccess,
		ServiceAccounts:                    client.ServiceAccounts,
		PublicClient:                       client.PublicClient,
		FrontChannelLogout:                 client.FrontChannelLogout,
		Protocol:                           client.Protocol,
		FullScopeAllowed:                   client.FullScopeAllowed,
		NodeReRegistrationTimeout:          client.NodeReRegistrationTimeout,
		DefaultClientScopes:                client.DefaultClientScopes,
		OptionalClientScopes:               client.OptionalClientScopes,
		Access:                             client.Access,
		ClientTemplate:                     client.ClientTemplate,
		UseTemplateConfig:                  client.UseTemplateConfig,
		RootClientRealm:                    client.RootClientRealm,
		AuthorizationServicesEnabled:       client.AuthorizationServicesEnabled,
		ProtocolMappers:                    toProtocolMapperResponses(client.ProtocolMappers),
		DefaultRoles:                       client.DefaultRoles,
		AuthorizationURL:                   client.AuthorizationURL,
		TlsRequired:                        client.TlsRequired,
		Attributes:                         client.Attributes,
		AuthenticationFlowBindingOverrides: client.AuthenticationFlowBindingOverrides,
		RegisteredNodes:                    client.RegisteredNodes,
	}
}

func toClientResponses(clients []model.Client) []ClientResponse {
	out := make([]ClientResponse, 0, len(clients))
	for i := range clients {
		out = append(out, toClientResponse(&clients[i]))
	}
	return out
}

func toProtocolMapperResponses(items []model.ProtocolMapper) []ProtocolMapper {
	out := make([]ProtocolMapper, 0, len(items))
	for _, item := range items {
		out = append(out, ProtocolMapper{
			ID:              item.ID,
			Name:            item.Name,
			Protocol:        item.Protocol,
			ProtocolMapper:  item.ProtocolMapper,
			ConsentRequired: item.ConsentRequired,
			ConsentText:     item.ConsentText,
			Config:          item.Config,
		})
	}
	return out
}

func toClientRoleResponse(role keycloak.ClientRoleRep) ClientRoleResponse {
	return ClientRoleResponse{
		ID:          role.ID,
		Name:        role.Name,
		Description: role.Description,
	}
}

func toClientRoleResponses(roles []keycloak.ClientRoleRep) []ClientRoleResponse {
	out := make([]ClientRoleResponse, 0, len(roles))
	for _, role := range roles {
		out = append(out, toClientRoleResponse(role))
	}
	return out
}
