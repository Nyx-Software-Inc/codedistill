-- =============================================================================
--  Copyright (c) 2026 Nyx Software, Inc.  All rights reserved.
--  CodeDistill
--  Property of Nyx Software, Inc., provided under a dual license: the GNU Affero General
--  Public License v3.0 (see the LICENSE file) and, separately, a commercial
--  license available from Nyx Software, Inc. Use outside the terms of one of those
--  licenses is prohibited.
--  SPDX-License-Identifier: AGPL-3.0-only OR LicenseRef-Nyx-Commercial
-- =============================================================================

-- A model for each challenger (docs/design/coordinator-agent.md, "Who plays
-- it"). A lens with no row here runs on the challenger step's model. The
-- Security Exploiter is a lens like the others here: security, code,
-- compatibility, failure, design.
CREATE TABLE workflow_lens_providers (
  workflow_id TEXT NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
  lens        TEXT NOT NULL,
  provider_id TEXT NOT NULL REFERENCES model_providers(id) ON DELETE CASCADE,
  PRIMARY KEY (workflow_id, lens)
);
