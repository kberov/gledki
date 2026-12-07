package gledki

import (
	"fmt"
	"reflect"
)

// nestedKindErrMsg ends the error of [nestedKind] for a nested call without a
// value, after the call; the tests check the same text.
const nestedKindErrMsg = "has no value; only a part of If, IfElse or Unless, a Deferred parameter and the value of Set can be such a call"

// nestedKind decides, when the template is compiled, how the call `inner` is
// passed as the argument `i` (from 0) of the call `outer`, as in Go. `T` is
// the type of the parameter, `R` the type of the result of `inner`:
//
//  1. The parameter is a part of If, IfElse or Unless or a [Deferred]
//     parameter ([param.written]) or the value of Set ([param.kept]): argCall,
//     deferred. The outer call gets a [TagFunc], which runs `inner` only when
//     it is written; for a Deferred parameter [parseCallExpr] makes the kind
//     argDeferred, and the function gets a [Deferred] (see
//     [argument.deferred]). So a part, which
//     is not chosen, is not run, as a branch of if in Go, and Set keeps the
//     call, as a closure.
//  2. Anywhere else `inner` runs at once, before the outer call, as f(g()) in
//     Go:
//     - `inner` has no value (If, IfElse, Unless, Exec, Set): an error;
//     - `R` is any: argNow; [arg] checks the type of the result at execution;
//     - `R` is assignable to `T`, also to any or TagFunc: argNow. The returned
//     type is `T`, when the result must be converted to it (see
//     [argument.to]);
//     - otherwise: an error.
func nestedKind(outer *call, i int, inner *call) (argKind, reflect.Type, error) {
	p, r := outer.fn.params[i], inner.fn.result
	switch {
	case p.written || p.kept:
		return argCall, nil, nil
	case r == nil:
		return 0, nil, fmt.Errorf("%s: argument %d: %s "+nestedKindErrMsg, outer.text, i+1, inner.text)
	case r == anyType:
		return argNow, nil, nil
	case r.AssignableTo(p.typ):
		return argNow, conversionTo(r, p.typ), nil
	}
	return 0, nil, fmt.Errorf("%s: argument %d: %s returns %s, not %s", outer.text, i+1, inner.text, r, p.typ)
}

// anyType is the type any.
var anyType = reflect.TypeFor[any]()

// conversionTo returns `t`, when a value of type `r`, which is assignable to
// `t`, must be converted to be a `t` in an any: [arg] asserts the exact type.
// For an interface `t` the assertion works without a conversion.
func conversionTo(r, t reflect.Type) reflect.Type {
	if r == t || t.Kind() == reflect.Interface {
		return nil
	}
	return t
}

// nowValue runs the nested call of the argument `a` in the execution `e` and
// returns its result, converted to [argument.to], when it is set.
func (a *argument) nowValue(e *execution) any {
	v := a.call.value(e)
	if a.to != nil {
		return reflect.ValueOf(v).Convert(a.to).Interface()
	}
	return v
}

// value runs the call `c` in the execution `e` and returns its result (see
// [builtin.value]). The arguments get their values as in [call.run]; the loop
// is repeated here, so that run stays without extra calls. Only a function of
// the user has a value. Its [Deferred] parameter gets a Deferred (argDeferred),
// but no argument here is of kind argCall: that is only a part of If, IfElse
// or Unless or the value of Set, which have no value (see [nestedKind]). If
// one is, it is a mistake in gledki, and value panics instead of passing nil.
func (c *call) value(e *execution) any {
	if len(c.args) == 0 {
		return c.fn.value(e, c, nil)
	}
	top := e.top
	start := len(top.args)
	for i := range c.args {
		a := &c.args[i]
		var v any
		switch a.kind {
		case argKey:
			v = keyValue(e.stash, a.text)
		case argLiteral:
			v = a.value
		case argField:
			v = a.field.value(e.stash)
		case argNow:
			v = a.nowValue(e)
		case argDeferred:
			v = a.deferred(e, c, i)
		default:
			panic(fmt.Sprintf("%s: argument %d (%s) is a deferred call, which cannot be passed to a call run at once",
				c.text, i+1, a.text))
		}
		top.args = append(top.args, v)
	}
	end := len(top.args)
	r := c.fn.value(e, c, top.args[start:end:end])
	clear(top.args[start:end])
	top.args = top.args[:start]
	return r
}
