-- pull is always granted (push implies pull at the docker protocol level
-- anyway) -- normalize any push-only rows. push remains the optional grant.
UPDATE registry_credential SET can_pull = TRUE;
