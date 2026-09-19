-- Тоггл для стратегии "hold": решает, деградирует ли ожидание SIM-якоря до "reassign",
-- когда SIM закрепляется за устройством ДРУГОГО аккаунта (см.
-- docs/plans/2026-09-09-hold-strategy-anchors.md). DEFAULT true сохраняет сегодняшнее
-- поведение (безусловная деградация) для существующих аккаунтов.
ALTER TABLE users ADD COLUMN hold_degrade_to_reassign BOOLEAN NOT NULL DEFAULT true;
