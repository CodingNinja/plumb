---
status: "accepted"
date: 2023-11-02
decision-makers: Dana, Lee
---

# Use PostgreSQL for the primary store

## Context and Problem Statement

Which database should hold the primary data? We need transactions and JSON columns.

## Considered Options

* PostgreSQL
* MySQL
* MongoDB

## Decision Outcome

Chosen option: "PostgreSQL", because it supports both transactions and JSON columns.

### Consequences

* Good, because one engine covers both needs.
* Bad, because the team has little operational experience.

## Pros and Cons of the Options

### PostgreSQL

* Good, because mature transactions
* Good, because JSONB columns
* Bad, because tuning needs expertise

### MySQL

* Good, because widely known
* Bad, because weaker JSON support

### MongoDB

* Bad, because transactions are limited
