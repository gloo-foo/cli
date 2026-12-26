// Package cli turns a command package into a Unix program.
//
// A program declares a [Program], which is its name, its flags and a [Build], and
// calls [Main]. This package reads the arguments, runs the pipeline and reports
// the failure. A program does not import the framework.
package cli
