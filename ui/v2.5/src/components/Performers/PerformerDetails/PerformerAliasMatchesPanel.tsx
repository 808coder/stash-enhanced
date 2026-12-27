import React from "react";
import { useIntl } from "react-intl";
import * as GQL from "src/core/generated-graphql";
import { useBulkSceneUpdate } from "src/core/StashService";
import { usePerformerAliasFilterHook } from "src/core/performers";
import { showWhenSelected } from "src/components/List/ItemList";
import { View } from "src/components/List/views";
import { FilteredSceneList } from "src/components/Scenes/SceneList";
import { useToast } from "src/hooks/Toast";
import { PatchComponent } from "src/patch";

interface IPerformerAliasMatchesPanel {
  active: boolean;
  performer: GQL.PerformerDataFragment;
  alias: string;
}

/** Scenes that mention an alias but are not linked to the performer yet. */
export const PerformerAliasMatchesPanel: React.FC<IPerformerAliasMatchesPanel> =
  PatchComponent(
    "PerformerAliasMatchesPanel",
    ({ active, performer, alias }) => {
      const intl = useIntl();
      const Toast = useToast();
      const filterHook = usePerformerAliasFilterHook(performer, alias);
      const [updateScenes] = useBulkSceneUpdate();

      async function onAssign(
        _result: GQL.FindScenesQueryResult,
        _filter: unknown,
        selectedIds: Set<string>
      ) {
        const ids = Array.from(selectedIds);
        await updateScenes({
          variables: {
            input: {
              ids,
              performer_ids: {
                ids: [performer.id],
                mode: GQL.BulkUpdateIdMode.Add,
              },
            },
          },
        });
        Toast.success(
          intl.formatMessage(
            { id: "alias_matches.assigned" },
            { count: ids.length, performer: performer.name }
          )
        );
      }

      return (
        <FilteredSceneList
          filterHook={filterHook}
          alterQuery={active}
          view={View.PerformerAliasMatches}
          extraOperations={[
            {
              text: intl.formatMessage(
                { id: "alias_matches.assign" },
                { performer: performer.name }
              ),
              onClick: onAssign,
              isDisplayed: showWhenSelected,
              postRefetch: true,
            },
          ]}
        />
      );
    }
  );
