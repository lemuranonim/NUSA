-- Existing v0.4 worlds receive the same explicit district oversight scopes
-- as fresh initialization. Village deliberation remains with its three BPD seats.
INSERT INTO governance.delegations(office_id,region_id,permission)
SELECT o.id,r.id,p.permission
FROM governance.offices o
JOIN world.regions r ON r.world_id=o.world_id AND r.parent_region_id=o.region_id
CROSS JOIN (VALUES ('audit.verify'),('office.suspend')) p(permission)
WHERE o.code='CAMAT' AND r.region_type IN ('village','urban_village')
ON CONFLICT DO NOTHING;
