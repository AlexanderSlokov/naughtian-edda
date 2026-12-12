---- MODULE canary ----
\* Edda translated this module from canary.hcl. Do not edit it.
EXTENDS Naturals, Sequences

\* canary.hcl:1 const
nodes == {"node1", "node2"}

VARIABLES phase, halted, lease
vars == <<phase, halted, lease>>

\* canary.hcl:5 state
Init ==
    /\ phase = [n \in nodes |-> "idle"]
    /\ halted = [n \in nodes |-> FALSE]
    /\ lease = "none"

\* canary.hcl:11 step "Apply"
Apply ==
    \E each \in nodes :
        /\ ~halted[each] /\ phase[each] = "idle" /\ lease = "none"
        /\ phase' = [phase EXCEPT ![each] = "applying"]
        /\ lease' = each
        /\ UNCHANGED <<halted>>

\* canary.hcl:20 step "Finish"
Finish ==
    \E each \in nodes :
        /\ phase[each] = "applying"
        /\ phase' = [phase EXCEPT ![each] = "idle"]
        /\ lease' = "none"
        /\ UNCHANGED <<halted>>

\* canary.hcl:29 step "Halt"
Halt ==
    \E each \in nodes :
        /\ ~halted[each] /\ phase[each] = "idle"
        /\ halted' = [halted EXCEPT ![each] = TRUE]
        /\ UNCHANGED <<phase, lease>>

\* canary.hcl:35 step "Recover"
Recover ==
    \E each \in nodes :
        /\ halted[each]
        /\ halted' = [halted EXCEPT ![each] = FALSE]
        /\ UNCHANGED <<phase, lease>>

\* canary.hcl:41 invariant "1 node applies at a time"
Invariant_1NodeAppliesAtATime == \A n \in nodes : phase[n] # "applying" \/ lease = n

\* canary.hcl:45 invariant "a halted node does not apply"
AHaltedNodeDoesNotApply == ~(\E n \in nodes : halted[n] /\ phase[n] = "applying")

Next == Apply \/ Finish \/ Halt \/ Recover

Spec == Init /\ [][Next]_vars
====
