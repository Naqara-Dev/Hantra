-- Projects that ship a prebuilt image instead of building a folder or repo.
ALTER TABLE projects ADD COLUMN image TEXT NOT NULL DEFAULT '';
