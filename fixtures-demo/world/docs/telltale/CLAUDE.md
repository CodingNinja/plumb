# CLAUDE.md

Guidance for Claude Code when working in telltale.

## Commands

- Build the Swift modules with `make build`.
- Run the dashboard tests with `npm test`.

## Layout

- Authentication lives in `src/legacy/auth.ts`; read it before changing login.
- Tests live in /spec.

## Code style

- Indent with four spaces.
- Keep lines under 120 columns.
- Prefer early returns over nested conditionals.
- Name types in UpperCamelCase and functions in lowerCamelCase.
- Write a doc comment for every public declaration.
- Avoid abbreviations in identifiers.
- Keep functions short enough to read without scrolling.
- Order imports alphabetically.

## State management

- Use Observation; Combine is banned.

## Data

- Use SQLite only; the project has no other database.

## Database changes

- Never add database migrations without asking first.
