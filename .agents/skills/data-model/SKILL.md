---
name: data-model
description: >-
  Designs and evolves the data model and domain entities before implementation, supporting PostgreSQL, MongoDB, and DynamoDB.
  Use after architecture-guardrails when persistence or schema changes are involved.
---

# Data Model

## Mission

Define the design of domain entities and the persistence schema based on the project's database engine (PostgreSQL, MongoDB, or DynamoDB), ensuring integrity, consistency, and alignment with access patterns before writing tests and code.

## Input

Handoff from `architecture-guardrails` with technical boundaries and architectural decisions.

## Procedure

1. **Identify the project's configured database:**
   - Check `AGENTS.md` and `internal/storage/` to identify the persistence engine:
     - `PostgreSQL` (Relational / SQL)
     - `MongoDB` (Document / BSON)
     - `DynamoDB` (NoSQL Key-Value / Single-Table)

2. **Model according to the paradigm:**
   - **PostgreSQL (Relational):**
     - Map tables, columns, and idiomatic SQL types (`uuid`, `timestamptz`, `text`, `numeric`).
     - Define primary and foreign keys with explicit referential actions (`ON DELETE RESTRICT`).
     - Declare integrity constraints (`NOT NULL`, `UNIQUE`, `CHECK`).
   - **MongoDB (Document):**
     - Structure BSON document schemas and Go struct tags (`bson:"field"`).
     - Explicitly decide between *embedding* (data read together with a coupled lifecycle) and *referencing* (high-cardinality 1:N relationships).
     - Define schema validation rules for collections.
   - **DynamoDB (NoSQL / Key-Value):**
     - Map all *access patterns* before defining keys.
     - Define composite keys: Partition Key (`PK`) and Sort Key (`SK`) with semantic prefixes (e.g., `USER#123`, `ORDER#456`).
     - Design Global Secondary Indexes (GSIs) only for queries not served by the base PK/SK pair.

3. **Domain Mapping:**
   - Specify pure Go domain structs in `internal/domain/`, preserving separation between the domain model and the database persistence model.

## What NOT to Do

- Do not write driver or repository code (that belongs to `dev-implementation`).
- Do not create final migration scripts (migrations are written in `dev-implementation` and reviewed by `migration-reviewer`).
- Do not mix paradigms or suggest multiple databases for the same project (invariant D-09).
- Do not violate the no-CGO invariant in desktop projects (CGO-based SQLite drivers are forbidden on desktop).

## Routing

Always route to `test-writer`.

## Mandatory Output

The handoff contract block, including:
- `DOMAIN_ENTITIES`: specified business structs and fields.
- `DATABASE_SCHEMA`: specification of tables/collections/keys for the project's database.
- `ACCESS_PATTERNS`: list of expected queries and read patterns.
