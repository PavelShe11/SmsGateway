<template>
  <div style="display:flex;align-items:center;justify-content:space-between;padding:0 0 8px">
    <div style="font-size:11px;font-weight:700;color:#8A9199;text-transform:uppercase;letter-spacing:0.06em">
      <slot/>
    </div>
    <slot name="right"/>
  </div>
</template>
