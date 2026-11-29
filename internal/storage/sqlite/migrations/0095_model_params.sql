-- =============================================================================
--  Copyright (c) 2026 Nyx Software, Inc.  All rights reserved.
--  CodeDistill
--  Property of Nyx Software, Inc., provided under a dual license: the GNU Affero General
--  Public License v3.0 (see the LICENSE file) and, separately, a commercial
--  license available from Nyx Software, Inc. Use outside the terms of one of those
--  licenses is prohibited.
--  SPDX-License-Identifier: AGPL-3.0-only OR LicenseRef-Nyx-Commercial
-- =============================================================================

-- How a model runs, per role (docs/design/model-parameters.md). The knobs a
-- role sets on its model live on the agent-plus-model binding: the workflow
-- step, or the lens binding for a challenger with a model of its own. JSON
-- keyed by knob, because the knobs are data the protocol publishes and the
-- model's description filters: a knob a vendor adds next month must not need
-- a schema change. '{}' is "the model's own defaults", which is what every
-- existing row means.
ALTER TABLE workflow_steps ADD COLUMN params TEXT NOT NULL DEFAULT '{}';
ALTER TABLE workflow_lens_providers ADD COLUMN params TEXT NOT NULL DEFAULT '{}';

-- What the model said about itself when asked: capabilities (thinking, tools,
-- vision) and its own default parameters. Read-only; a user's choices are on
-- the bindings above, never here.
ALTER TABLE model_providers ADD COLUMN described TEXT NOT NULL DEFAULT '{}';

-- What each run actually ran with, so two runs of the same role on the same
-- model with different knobs are different evidence.
ALTER TABLE agent_runs ADD COLUMN params TEXT NOT NULL DEFAULT '{}';
