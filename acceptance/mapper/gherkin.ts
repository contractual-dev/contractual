import { readFileSync } from 'node:fs';
import { AstBuilder, GherkinClassicTokenMatcher, Parser, compile } from '@cucumber/gherkin';
import { IdGenerator, type FeatureChild, type RuleChild } from '@cucumber/messages';

export function readFeature(file: string) {
  const id = IdGenerator.incrementing();
  const parser = new Parser(new AstBuilder(id), new GherkinClassicTokenMatcher());
  const doc = parser.parse(readFileSync(file, 'utf8'));
  const feature = doc.feature;
  if (!feature) throw Error('Missing Feature in ' + file);

  // The compiler expands examples and backgrounds. Recover literal keywords and rule names
  // from the corresponding syntax nodes so that And and But remain distinguishable.
  const scenarios = new Map<string, { rule: string; name: string }>();
  const rows = new Map<string, Record<string, string>>();
  const keywords = new Map<string, string>();
  function visit(children: readonly (FeatureChild | RuleChild)[], rule = '') {
    for (const child of children) {
      if ('rule' in child && child.rule) visit(child.rule.children, child.rule.name);
      for (const step of (child.background ?? child.scenario)?.steps ?? [])
        keywords.set(step.id, step.keyword.trim());
      const scenario = child.scenario;
      if (!scenario) continue;
      scenarios.set(scenario.id, { rule, name: scenario.name });
      for (const examples of scenario.examples) {
        const keys = examples.tableHeader?.cells.map((c) => c.value) ?? [];
        for (const row of examples.tableBody)
          rows.set(row.id, Object.fromEntries(row.cells.map((c, i) => [keys[i], c.value])));
      }
    }
  }
  visit(feature.children);
  const cases = compile(doc, file, id).map((pickle) => {
    const [scenarioId, row] = pickle.astNodeIds;
    const { rule, name } = scenarios.get(scenarioId)!;
    return {
      rule,
      name,
      title: pickle.name + (row ? ' [line ' + pickle.location!.line + ']' : ''),
      tag: pickle.tags.map((t) => t.name),
      values: rows.get(row) ?? {},
      steps: pickle.steps.map((s) => ({
        label: keywords.get(s.astNodeIds[0]) + ' ' + s.text,
        argument: s.argument,
      })),
    };
  });
  return { name: feature.name, cases };
}
