const {
  nodes = set("node1", "node2")
}

state {
  phase  = { for n in nodes : n => "idle" }
  halted = { for n in nodes : n => false }
  lease  = "none"
}

step "Apply" {
  for_each = nodes
  when     = !halted[each] && phase[each] == "idle" && lease == "none"
  after    = {
    phase[each] = "applying"
    lease       = each
  }
}

step "Finish" {
  for_each = nodes
  when     = phase[each] == "applying"
  after    = {
    phase[each] = "idle"
    lease       = "none"
  }
}

step "Halt" {
  for_each = nodes
  when     = !halted[each] && phase[each] == "idle"
  after    = { halted[each] = true }
}

step "Recover" {
  for_each = nodes
  when     = halted[each]
  after    = { halted[each] = false }
}

invariant "1 node applies at a time" {
  check = all([for n in nodes : phase[n] != "applying" || lease == n])
}

invariant "a halted node does not apply" {
  check = !any([for n in nodes : halted[n] && phase[n] == "applying"])
}
