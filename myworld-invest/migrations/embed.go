// Package migrations holds the invest schema as goose SQL files, embedded in the binary so the
// service migrates itself at startup. 00001..00005 are the Flyway V1..V5 files of the Java
// service, same SQL; 00006 onward are goose-only. Add new changes as the next number and never
// edit an applied file.
package migrations

import "embed"

// FS is the migration files at the root of this package.
//
//go:embed *.sql
var FS embed.FS

// LastFlyway is the highest version the Java service's Flyway applied. pgdb.AdoptFlyway records
// up to this version as applied on a database Flyway managed.
const LastFlyway = 5
