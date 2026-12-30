-- =====================================================
-- Clients
-- =====================================================

-- name: UpsertClient :exec
INSERT INTO client (
    id,
    client_id,
    name,
    description,
    icon,
    base_url,
    root_url,
    admin_url,
    public_client,
    redirect_uris,
    web_origins,
    enabled,
    attributes
)
VALUES (
    $1, 
    $2, 
    $3, 
    $4,  
    $5,  
    $6, 
    $7, 
    $8, 
    $9,  
    $10, 
    $11, 
    $12,
    $13  
)
ON CONFLICT (client_id)
DO UPDATE SET
    name          = EXCLUDED.name,
    description   = EXCLUDED.description,
    icon          = EXCLUDED.icon,
    base_url      = EXCLUDED.base_url,
    root_url      = EXCLUDED.root_url,
    admin_url     = EXCLUDED.admin_url,
    public_client = EXCLUDED.public_client,
    redirect_uris = EXCLUDED.redirect_uris,
    web_origins   = EXCLUDED.web_origins,
    enabled       = EXCLUDED.enabled,
    attributes    = EXCLUDED.attributes,
    updated_at    = NOW();

-- name: UpdateClientEnabled :exec
UPDATE client
SET enabled = $2, updated_at = now()
WHERE id = $1;


-- name: DeleteClient :exec
DELETE FROM client
WHERE id = $1;
