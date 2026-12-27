import { IntlShape } from "react-intl";
import escapeRegExp from "lodash-es/escapeRegExp";
import { CriterionModifier, SceneFilterType } from "src/core/generated-graphql";
import { ILabeledId } from "../types";
import { Criterion, CriterionOption } from "./criterion";

// Must match the rules of getPathQueryRegex in pkg/match/path.go, which is used
// by auto-tag: whole words only, and a space matches any number of separators.
// The result is evaluated by Go, not by the browser.
function aliasToRegex(alias: string) {
  const name = escapeRegExp(alias.trim()).replaceAll(" ", "[.\\-_ ]*");
  return `(?i)(?:^|_|[^\\p{L}\\d])${name}(?:$|_|[^\\p{L}\\d])`;
}

export const PerformerAliasCriterionOption = new CriterionOption({
  messageID: "alias_matches.title",
  type: "performer_alias",
  // only set by the alias matches tab of the performer page
  hidden: true,
  makeCriterion: () => new PerformerAliasCriterion(),
});

interface IPerformerAliasValue {
  alias: string;
  performer: ILabeledId;
}

// Matches scenes that mention an alias of a performer in the path, title or
// original title, and that are not linked to the performer yet.
export class PerformerAliasCriterion extends Criterion {
  public value: IPerformerAliasValue = {
    alias: "",
    performer: { id: "", label: "" },
  };

  constructor() {
    super(PerformerAliasCriterionOption);
  }

  protected cloneValues() {
    this.value = {
      ...this.value,
      performer: { ...this.value.performer },
    };
  }

  public isValid(): boolean {
    return !!this.value.alias.trim() && !!this.value.performer.id;
  }

  public getLabel(intl: IntlShape): string {
    return intl.formatMessage(
      { id: "alias_matches.tab" },
      { alias: this.value.alias }
    );
  }

  public applyToCriterionInput(input: Record<string, unknown>): void {
    if (!this.isValid()) return;

    const regex = {
      value: aliasToRegex(this.value.alias),
      modifier: CriterionModifier.MatchesRegex,
    };

    // The exclusion is on its own level, since OR applies to all criteria of
    // the level it is on. It is not merged into the performers criterion,
    // since that ignores exclusions for some modifiers.
    const filter: SceneFilterType = {
      performers: {
        value: [this.value.performer.id],
        modifier: CriterionModifier.Excludes,
      },
      AND: {
        path: regex,
        OR: {
          title: regex,
          OR: {
            custom_fields: [
              {
                field: "original_title",
                value: [regex.value],
                modifier: regex.modifier,
              },
            ],
          },
        },
      },
    };

    input.AND = filter;
  }

  public toQueryParams(): Record<string, unknown> {
    return {
      type: this.criterionOption.type,
      value: this.value,
    };
  }

  public fromDecodedParams(i: Record<string, unknown>): void {
    this.value = i.value as IPerformerAliasValue;
    this.cloneValues();
  }

  // never part of a saved filter: it is not in the user's filter
  public applyToSavedCriterion(): void {}

  public setFromSavedCriterion(): void {}
}
