import test from "node:test";
import assert from "node:assert/strict";

import {
  buildPokemonFormOptions,
  buildPokemonGenerationOptions,
  buildFormGenerationSwitcher,
  resolvePokemonDisplayVariant,
  normalizeTypeName,
  splitTypeNames,
  formatGenerationLabel,
  formatIntroducedGeneration,
} from "./helpers.ts";
import { calcChampionsStat, calcClassicStat, evToSp, getNatureMultiplier } from "./statCalcModel.ts";
import { proxyImageUrl } from "./imageProxy.ts";
import { getApiBaseUrl } from "./runtimeConfig.ts";

test("normalizes Pokemon type names to the canonical Chinese name", () => {
  // 中文名原样返回
  assert.equal(normalizeTypeName("火"), "火");
  // 英文名归一化到中文
  assert.equal(normalizeTypeName("Fire"), "火");
  // 内部 key 归一化到中文
  assert.equal(normalizeTypeName("flying"), "飞行");
  // 数字 ID（字符串）归一化到中文
  assert.equal(normalizeTypeName("2"), "火");
  // 未知名按原值 trim 返回
  assert.equal(normalizeTypeName("  未知属性  "), "未知属性");
  // 空值返回空串
  assert.equal(normalizeTypeName(null), "");
  assert.equal(normalizeTypeName(undefined), "");
});

test("splits concatenated Chinese type names into individual types", () => {
  // 单个属性原样返回
  assert.deepEqual(splitTypeNames("火"), ["火"]);
  // 拼接的双属性按最长匹配优先拆分，避免「飞」误吞「飞行」
  assert.deepEqual(splitTypeNames("火飞行"), ["火", "飞行"]);
  assert.deepEqual(splitTypeNames("飞行火"), ["飞行", "火"]);
  // 空值返回空数组
  assert.deepEqual(splitTypeNames(""), []);
  assert.deepEqual(splitTypeNames(null), []);
});

test("calculates nature modifiers from shared constants", () => {
  assert.equal(getNatureMultiplier("爽朗", "spe"), 1.1);
  assert.equal(getNatureMultiplier("爽朗", "spa"), 0.9);
  assert.equal(getNatureMultiplier("认真", "atk"), 1);
  // 慢吞吞: +特攻 / -防御; 马虎: +特攻 / -特防
  assert.equal(getNatureMultiplier("慢吞吞", "spa"), 1.1);
  assert.equal(getNatureMultiplier("慢吞吞", "def"), 0.9);
  assert.equal(getNatureMultiplier("慢吞吞", "spd"), 1);
  assert.equal(getNatureMultiplier("马虎", "spa"), 1.1);
  assert.equal(getNatureMultiplier("马虎", "spd"), 0.9);
  assert.equal(getNatureMultiplier("马虎", "def"), 1);
});

test("handles Shedinja base HP 1 special case in classic and Champions calculators", () => {
  assert.equal(calcClassicStat(1, 31, 252, 50, "认真", "hp"), 1);
  assert.equal(calcClassicStat(1, 31, 252, 100, "认真", "hp"), 1);
  assert.equal(calcChampionsStat(1, 32, "认真", "hp"), 1);
});

test("does not inherit default secondary type when alternate form is single-typed", () => {
  const detail = {
    nameZh: "太阳珊瑚",
    primaryType: "水",
    secondaryType: "岩石",
    forms: [
      {
        id: 1,
        formKey: "default",
        nameZh: "太阳珊瑚",
        isDefault: true,
        primaryType: "水",
        secondaryType: "岩石",
      },
      {
        id: 2,
        formKey: "galar",
        nameZh: "太阳珊瑚（伽勒尔的样子）",
        isDefault: false,
        primaryType: "幽灵",
        secondaryType: "",
      },
    ],
  };

  const display = resolvePokemonDisplayVariant(detail, 9, 2, 1);
  assert.equal(display.primaryType, "幽灵");
  assert.equal(display.secondaryType, "");
});

test("resolves per-form height/weight/category and guards Gigantamax unknown weight", () => {
  const detail = {
    nameZh: "喷火龙",
    category: "火焰宝可梦",
    heightM: 1.7,
    weightKg: 90.5,
    forms: [
      { id: 1, formKey: "default", formCategory: "default", nameZh: "喷火龙", isDefault: true, heightM: 1.7, weightKg: 90.5 },
      { id: 2, formKey: "mega-x", formCategory: "mega", nameZh: "超级喷火龙X", isDefault: false, heightM: 1.7, weightKg: 110.5 },
      { id: 3, formKey: "gmax", formCategory: "gigantamax", nameZh: "超极巨化喷火龙", isDefault: false, heightM: 28.0 },
    ],
  };

  const megaDisplay = resolvePokemonDisplayVariant(detail, 9, 2, 9);
  assert.equal(megaDisplay.heightM, 1.7);
  assert.equal(megaDisplay.weightKg, 110.5);
  assert.equal(megaDisplay.category, "火焰宝可梦");

  const gmaxDisplay = resolvePokemonDisplayVariant(detail, 9, 3, 9);
  assert.equal(gmaxDisplay.heightM, 28.0);
  assert.equal(gmaxDisplay.weightKg, undefined);
});

test("converts classic EV investment to Champions SP", () => {
  assert.equal(evToSp(0), 0);
  assert.equal(evToSp(4), 1);
  assert.equal(evToSp(252), 32);
});

test("resolves generation-specific form data for display", () => {
  const detail = {
    nameZh: "测试兽",
    abilities: ["普通特性"],
    hiddenAbility: "隐藏特性",
    baseStats: { hp: 1, atk: 1, def: 1, spa: 1, spd: 1, spe: 1 },
    forms: [
      {
        id: 10,
        formKey: "default",
        nameZh: "普通形态",
        isDefault: true,
        primaryType: "一般",
        secondaryType: "",
        abilities: [{ nameZh: "早期特性", isHidden: false }],
        baseStats: { hp: 10, atk: 20, def: 30, spa: 40, spd: 50, spe: 60 },
        images: { official: { url: "/normal.png" } },
        statVariants: [
          { generation: 0, baseStats: { hp: 11, atk: 21, def: 31, spa: 41, spd: 51, spe: 61 } },
          { generation: 2, baseStats: { hp: 12, atk: 22, def: 32, spa: 42, spd: 52, spe: 62 } },
        ],
        typeVariants: [
          { generation: 0, primaryType: "一般" },
          { generation: 2, primaryType: "火", secondaryType: "飞行" },
        ],
        abilityVariants: [
          { generation: 0, abilities: [{ nameZh: "早期特性", isHidden: false }] },
          { generation: 2, abilities: [{ nameZh: "新特性", isHidden: false, abilityId: 99 }] },
          { generation: 99, gameVersionCode: "CHAMP", abilities: [{ nameZh: "冠军专属特性", isHidden: false, abilityId: 315 }] },
        ],
      },
    ],
  };

  const genOptions = buildPokemonGenerationOptions(detail);
  assert.deepEqual(genOptions, [1, 2, 3, 4, 5, 6, 7, 8, 9, 99]);

  const formOptions = buildPokemonFormOptions(detail, 2);
  assert.equal(formOptions[0].primaryType, "火");
  assert.equal(formOptions[0].baseStats.spe, 62);

  const displayGen1 = resolvePokemonDisplayVariant(detail, 1, 10, 1);
  assert.equal(displayGen1.primaryType, "一般");
  assert.equal(displayGen1.abilityText, "早期特性");

  const display = resolvePokemonDisplayVariant(detail, 2, 10, 1);
  assert.equal(display.generation, 2);
  assert.equal(display.primaryType, "火");
  assert.equal(display.secondaryType, "飞行");
  assert.equal(display.abilityText, "新特性");
  assert.equal(display.abilitiesDetailed[0].abilityId, 99);

  // Champions (99) uses Champions override for ability while falling back to latest mainline stats/types.
  const displayChamp = resolvePokemonDisplayVariant(detail, 99, 10, 9);
  assert.equal(displayChamp.generation, 99);
  assert.equal(displayChamp.primaryType, "火");
  assert.equal(displayChamp.abilityText, "冠军专属特性");
  assert.equal(displayChamp.abilitiesDetailed[0].abilityId, 315);
});

test("buildFormGenerationSwitcher merges type, ability, and stat breakpoints cleanly", () => {
  // Pure type change (Magnemite: Gen 1 Electric -> Gen 2+ Electric/Steel)
  const magnemite = buildFormGenerationSwitcher({
    id: 81,
    typeVariants: [
      { generation: 0, primaryType: "电" },
      { generation: 2, primaryType: "电", secondaryType: "钢" },
    ],
  }, 9);
  assert.deepEqual(magnemite.changedDimensions, ["属性"]);
  assert.deepEqual(magnemite.options.map((o) => [o.label, o.targetGen]), [
    ["第 1 世代", 1],
    ["第 2 世代起", 2],
  ]);
  assert.equal(magnemite.activeIndex, 1);

  // Combined type (Gen 6) + ability (Gen 7 + Champions) breakpoints
  const multi = buildFormGenerationSwitcher({
    id: 36,
    typeVariants: [
      { generation: 0, primaryType: "一般" },
      { generation: 6, primaryType: "妖精" },
    ],
    abilityVariants: [
      { generation: 0, abilities: [{ nameZh: "飘浮", isHidden: false }] },
      { generation: 7, abilities: [{ nameZh: "咒术之躯", isHidden: false }] },
      { generation: 99, gameVersionCode: "CHAMP", abilities: [{ nameZh: "冠军特性", isHidden: false }] },
    ],
  }, 6);
  assert.deepEqual(multi.changedDimensions, ["属性", "特性"]);
  assert.deepEqual(multi.options.map((o) => o.label), [
    "第 5 世代及之前",
    "第 6 世代",
    "第 7 世代起",
    "Champions",
  ]);
  assert.equal(multi.activeIndex, 1);

  // Single-variant form returns null
  assert.equal(buildFormGenerationSwitcher({ id: 25, typeVariants: [{ generation: 0, primaryType: "电" }] }, 9), null);
});

test("rewrites 52Poke image URLs through backend image proxy", () => {
  assert.equal(
    proxyImageUrl("https://s1.52poke.com/wiki/1/10/HOME_001.png"),
    "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2F1%2F10%2FHOME_001.png",
  );
  assert.equal(
    proxyImageUrl("https://media.52poke.com/wiki/f/fe/Spr_8s_842GM.png"),
    "/api/image-proxy?url=https%3A%2F%2Fmedia.52poke.com%2Fwiki%2Ff%2Ffe%2FSpr_8s_842GM.png",
  );
  // Already proxied, local assets, and non-whitelisted hosts remain unchanged
  assert.equal(
    proxyImageUrl("/api/image-proxy?url=abc"),
    "/api/image-proxy?url=abc",
  );
  assert.equal(proxyImageUrl("/assets/type-icons/type-火@sm.png"), "/assets/type-icons/type-火@sm.png");
  assert.equal(proxyImageUrl("./assets/type-icons/type-火@sm.png"), "./assets/type-icons/type-火@sm.png");
  assert.equal(proxyImageUrl("https://example.com/test.png"), "https://example.com/test.png");
  assert.equal(proxyImageUrl(""), "");
  assert.equal(proxyImageUrl(null), "");
  // Supports explicit API base URL for split-domain deployment
  assert.equal(
    proxyImageUrl("https://s1.52poke.com/wiki/1/10/HOME_001.png", "https://api.example.com/"),
    "https://api.example.com/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2F1%2F10%2FHOME_001.png",
  );
});

test("resolves API base URL from runtime config with trailing slash stripped", () => {
  const prev = globalThis.__LOCALDEX_CONFIG__;
  try {
    delete globalThis.__LOCALDEX_CONFIG__;
    assert.equal(getApiBaseUrl(), "");

    globalThis.__LOCALDEX_CONFIG__ = { apiBaseUrl: " https://api.example.com/// " };
    assert.equal(getApiBaseUrl(), "https://api.example.com");
    assert.equal(
      proxyImageUrl("https://s1.52poke.com/wiki/1/10/HOME_001.png"),
      "https://api.example.com/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2F1%2F10%2FHOME_001.png",
    );
  } finally {
    if (prev === undefined) {
      delete globalThis.__LOCALDEX_CONFIG__;
    } else {
      globalThis.__LOCALDEX_CONFIG__ = prev;
    }
  }
});

test("formats generation 99 as Champions for generation and introduced labels", () => {
  assert.equal(formatGenerationLabel(99), "Champions");
  assert.equal(formatGenerationLabel("99"), "Champions");
  assert.equal(formatGenerationLabel(9), "第 9 世代");
  assert.equal(formatGenerationLabel(null), "");

  assert.equal(formatIntroducedGeneration(99), "Champions 引入");
  assert.equal(formatIntroducedGeneration("99"), "Champions 引入");
  assert.equal(formatIntroducedGeneration(3), "第 3 世代引入");
  assert.equal(formatIntroducedGeneration(undefined), "");
});
