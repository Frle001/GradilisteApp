-- Migration 041: Audit table for manual corrections to project material available quantities.
-- Only direktor and inženjer may perform corrections via PATCH /projects/:id/materials/:materialId/correct.
CREATE TABLE IF NOT EXISTS project_material_corrections (
    id              UUID          PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id      UUID          NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    project_id      UUID          NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    project_material_id UUID      NOT NULL REFERENCES project_materials(id) ON DELETE CASCADE,
    previous_qty    NUMERIC(12,2) NOT NULL,
    new_qty         NUMERIC(12,2) NOT NULL,
    delta           NUMERIC(12,2) NOT NULL GENERATED ALWAYS AS (new_qty - previous_qty) STORED,
    corrected_by    UUID          NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    reason          TEXT,
    created_at      TIMESTAMPTZ   NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_pmc_company_id      ON project_material_corrections(company_id);
CREATE INDEX idx_pmc_project_id      ON project_material_corrections(project_id);
CREATE INDEX idx_pmc_material_id     ON project_material_corrections(project_material_id);
CREATE INDEX idx_pmc_corrected_by    ON project_material_corrections(corrected_by);
CREATE INDEX idx_pmc_created_at      ON project_material_corrections(created_at);
