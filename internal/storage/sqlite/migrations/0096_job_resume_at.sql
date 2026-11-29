-- =============================================================================
--  Copyright (c) 2026 Nyx Software, Inc.  All rights reserved.
--  CodeDistill
--  Property of Nyx Software, Inc., provided under a dual license: the GNU Affero General
--  Public License v3.0 (see the LICENSE file) and, separately, a commercial
--  license available from Nyx Software, Inc. Use outside the terms of one of those
--  licenses is prohibited.
--  SPDX-License-Identifier: AGPL-3.0-only OR LicenseRef-Nyx-Commercial
-- =============================================================================

-- A job paused because its provider refused the account (a plan's usage
-- limit, a quota) resumes on its own once the limit resets. resume_at is
-- when; paused_by is 'limit'. Cleared when the job goes back in line.

ALTER TABLE jobs ADD COLUMN resume_at TIMESTAMP;
