-- 003: access points of a building on the floor plan — loading docks (receiving /
-- shipping), personnel entrances, emergency exits and stairs. Additive: existing
-- kinds and rows are unchanged.
ALTER TABLE floor_shapes DROP CONSTRAINT IF EXISTS floor_shapes_kind_check;
ALTER TABLE floor_shapes ADD CONSTRAINT floor_shapes_kind_check CHECK (kind IN (
    'wall','column','machine','conveyor','rack','door','label',
    'dock_in','dock_out','entrance','exit','stairs'));
