package main

type Environment struct {
	bindings map[string]Value
	parent   *Environment
}

func NewEnvironment(parent *Environment) *Environment {
	return &Environment{
		bindings: make(map[string]Value),
		parent:   parent,
	}
}

func (env *Environment) owner(name string) *Environment {
	for scope := env; scope != nil; scope = scope.parent {
		if _, found := scope.bindings[name]; found {
			return scope
		}
	}
	return nil
}
