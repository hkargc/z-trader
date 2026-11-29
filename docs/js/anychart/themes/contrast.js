/**
 * AnyChart is lightweight robust charting library with great API and Docs, that works with your stack and has tons of chart types and features.
 *
 * Theme: contrast
 * Version: 2.2.0 (2026-10-07)
 * License: https://www.anychart.com/buy/
 * Contact: sales@anychart.com
 * Copyright: AnyChart.com 2026. All rights reserved.
 */
(function(){
  (function(){
    function a(){
      return{
        fontColor: "#ffffff"
      }
    }
    function b(){
      return{
        fontColor: "#212121",
        background: {
          enabled: !0,
          fill: "#ffffff",
          stroke: "1 #616161"
        },
        padding: {
          top: 1,
          right: 3,
          bottom: 1,
          left: 3
        }
      }
    }
    function c(){
      var p=1<this.chart.getSeriesCount()?this.sourceColor: this.chart.palette().itemAt(this.iterator.getIndex());
      return p?p: this.sourceColor
    }
    function d(){
      return m.anychart.color.setThickness(this.sourceColor, 2)
    }
    function e(){
      return m.anychart.color.setOpacity(m.anychart.color.darken(this.sourceColor, .35), .6, !0)
    }
    function f(){
      return m.anychart.color.setOpacity(this.sourceColor, .5, !0)
    }
    function h(){
      return m.anychart.color.setThickness(m.anychart.color.darken(this.sourceColor, .35), 3)
    }
    function k(){
      return m.anychart.color.darken(this.sourceColor, .35)
    }
    function l(){
      return this.sourceColor
    }
    var m=this,
    n="#4469f1 #6e1c04 #028746 #df0f12 #172991 #8a6b75 #2012f7 #383e36 #635a87 #503551".split(" ");
    m.anychart=m.anychart||{};
    m.anychart.themes=m.anychart.themes||{};
    m.anychart.themes.contrast={
      palette: {
        type: "distinct",
        items: n
      },
      defaultFontSettings: {
        fontColor: "#212121"
      },
      defaultSimpleLabelsSettings: {
        fontColor: "#212121"
      },
      defaultTitle: {
        fontColor: "#212121"
      },
      defaultLinearColorScale: {
        colors: [
          "#4469f1",
          "#172991"
        ]
      },
      defaultOrdinalColorScale: {
        autoColors: function(p){
          return m.anychart.color.blendedHueProgression("#4469f1", "#172991", p)
        }
      },
      defaultAxis: {
        stroke: "#616161",
        title: {
          fontColor: "#212121"
        },
        labels: {
          fontColor: "#212121",
          background: {
            enabled: !0,
            fill: "#ffffff"
          }
        },
        minorLabels: {
          fontColor: "#212121"
        },
        ticks: {
          stroke: "#616161"
        },
        minorTicks: {
          stroke: "#616161"
        }
      },
      defaultGridSettings: {
        stroke: "#8f8f8f"
      },
      defaultMinorGridSettings: {
        stroke: {
          color: "#8f8f8f",
          dash: "2 2"
        }
      },
      defaultSeparator: {
        fill: "#ffffff 0.7"
      },
      defaultTooltip: {
        fontColor: "#ffffff",
        title: a(),
        contentInternal: a(),
        background: {
          fill: "#212121",
          stroke: "1 #ffffff"
        }
      },
      defaultCrosshairLabel: {
        fontColor: "#ffffff",
        background: {
          fill: "#212121",
          stroke: "1 #ffffff"
        }
      },
      defaultLegend: {
        fontColor: "#212121",
        paginator: {
          fontColor: "#212121",
          buttonsSettings: {
            normal: {
              stroke: "#212121",
              fill: "#616161"
            },
            hover: {
              stroke: "#212121",
              fill: "#212121"
            },
            pushed: {
              stroke: "#212121",
              fill: "#212121"
            },
            disabled: {
              stroke: "#8f8f8f",
              fill: "#ffffff"
            }
          }
        }
      },
      defaultScroller: {
        fill: "#ffffff",
        selectedFill: "#8f8f8f",
        outlineStroke: "1 #616161",
        thumbs: {
          normal: {
            fill: "#ffffff",
            stroke: "#212121"
          },
          hovered: {
            fill: "#e0e0e0",
            stroke: "#212121"
          }
        }
      },
      defaultNoDataLabel: {
        fontColor: "#212121"
      },
      defaultRangeMarkerSettings: {
        fill: "#8f8f8f 0.4",
        stroke: "1 #616161"
      },
      cartesianBase: {
        crosshair: {
          xStroke: "1 #212121",
          yStroke: "1 #212121"
        }
      },
      chart: {
        defaultAnnotationSettings: {
          base: {
            color: n[
              3
            ]
          },
          label: {
            background: {
              enabled: !0,
              fill: "#ffffff",
              stroke: "1 #616161"
            }
          }
        },
        defaultSeriesSettings: {
          ohlc: {
            normal: {
              risingStroke: "2 "+n[
                4
              ],
              fallingStroke: "2 "+n[
                3
              ]
            },
            hovered: {
              risingStroke: "3 #0f1b5e",
              fallingStroke: "3 #920a0b"
            }
          },
          rangeArea: {
            normal: {
              highStroke: d,
              lowStroke: d
            }
          },
          dumbbell: {
            hovered: {
              lowFill: k,
              highFill: k
            }
          },
          candlestick: {
            normal: {
              risingFill: n[
                4
              ],
              risingStroke: n[
                4
              ],
              fallingFill: n[
                3
              ],
              fallingStroke: n[
                3
              ]
            }
          },
          base: {
            normal: {
              fill: l,
              stroke: function(){
                return m.anychart.color.setThickness(this.sourceColor, 2)
              },
              labels: b()
            },
            hovered: {
              fill: k,
              stroke: "2 #212121"
            },
            selected: {
              labels: b()
            }
          },
          marker: {
            normal: {
              labels: {
                offsetY: 10
              }
            },
            hovered: {
              fill: k,
              stroke: "2 #212121"
            }
          },
          bubble: {
            normal: {
              fill: l
            },
            hovered: {
              fill: k,
              stroke: "2 #212121"
            }
          },
          areaLike: {
            normal: {
              fill: f,
              stroke: d
            },
            hovered: {
              fill: e,
              stroke: d
            },
            legendItem: {
              iconFill: l,
              iconStroke: l
            }
          },
          barLike: {
            normal: {
              fill: l,
              stroke: "1 #ffffff"
            },
            hovered: {
              fill: k,
              stroke: "2 #212121"
            },
            legendItem: {
              iconStroke: "none"
            }
          },
          lineLike: {
            normal: {
              stroke: function(){
                return m.anychart.color.setThickness(this.sourceColor, 2)
              },
              labels: {
                offsetY: 6
              }
            },
            hovered: {
              stroke: h
            }
          }
        }
      },
      pieFunnelPyramidBase: {
        normal: {
          stroke: "1.5 #ffffff"
        },
        hovered: {
          fill: k,
          stroke: "2 #212121"
        },
        connectorStroke: "#616161",
        outsideLabels: {
          autoColor: "#212121"
        },
        insideLabels: {
          autoColor: "#ffffff"
        }
      },
      waterfall: {
        connectorStroke: "#616161",
        defaultSeriesSettings: {
          waterfall: {
            normal: {
              fill: n[
                7
              ],
              stroke: n[
                7
              ],
              risingFill: n[
                4
              ],
              risingStroke: n[
                4
              ],
              fallingFill: n[
                3
              ],
              fallingStroke: n[
                3
              ]
            },
            hovered: {
              risingFill: "#0f1b5e",
              fallingFill: "#920a0b",
              risingStroke: "2 #212121",
              fallingStroke: "2 #212121"
            }
          }
        }
      },
      bullet: {
        defaultMarkerSettings: {
          fill: n[
            4
          ],
          stroke: "2 "+n[
            4
          ]
        },
        rangePalette: {
          type: "distinct",
          items: [
            "#424242",
            "#616161",
            "#757575",
            "#858585",
            "#8f8f8f"
          ]
        }
      },
      arcDiagram: {
        link: {
          normal: {
            fill: l
          }
        }
      },
      pert: {
        milestones: {
          color: n[
            0
          ],
          normal: {
            fill: l
          },
          hovered: {
            fill: k,
            stroke: "2 #212121"
          }
        },
        tasks: {
          color: n[
            0
          ],
          normal: {
            fill: l,
            stroke: l,
            dummyFill: l,
            lowerLabels: {
              fontOpacity: 1
            }
          },
          hovered: {
            fill: k,
            stroke: "2 #212121"
          }
        },
        criticalPath: {
          color: n[
            3
          ]
        }
      },
      venn: {
        color: n[
          0
        ],
        normal: {
          fill: f,
          stroke: d,
          labels: b()
        },
        hovered: {
          fill: e,
          stroke: "2 #212121"
        }
      },
      timeline: {
        defaultSeriesSettings: {
          moment: {
            normal: {
              stroke: function(){
                return{
                  color: this.sourceColor,
                  thickness: 1.5,
                  dash: "2 2"
                }
              },
              labels: b()
            }
          }
        }
      },
      calendar: {
        years: {
          title: {
            fontColor: "#757575"
          }
        },
        months: {
          stroke: "#616161",
          noDataStroke: "#8f8f8f"
        },
        days: {
          noDataFill: "#ffffff",
          noDataStroke: "#8f8f8f",
          noDataHatchFill: {
            type: "backward-diagonal",
            color: "#8f8f8f",
            thickness: 1,
            size: 6
          }
        }
      },
      mekko: {
        defaultSeriesSettings: {
          base: {
            normal: {
              labels: b()
            },
            hovered: {
              fill: k,
              stroke: "2 #212121"
            }
          }
        }
      },
      sunburst: {
        normal: {
          labels: a()
        },
        hovered: {
          fill: k,
          stroke: "2 #212121",
          labels: a()
        },
        tooltip: {
          fontColor: "#ffffff"
        }
      },
      pie: {
        normal: {
          outline: {
            fill: l
          }
        },
        hovered: {
          outline: {
            fill: l
          }
        },
        selected: {
          outline: {
            fill: l
          }
        }
      },
      heatMap: {
        defaultSeriesSettings: {
          heatMap: {
            normal: {
              labels: b()
            },
            hovered: {
              fill: "#212121",
              stroke: "2 #ffffff",
              labels: b()
            },
            selected: {
              labels: b()
            }
          }
        }
      },
      treeMap: {
        normal: {
          stroke: "1 #ffffff",
          labels: {
            fontColor: "#ffffff"
          },
          headers: {
            fontColor: "#212121",
            background: {
              enabled: !0,
              fill: "#ffffff",
              stroke: "#616161"
            }
          }
        },
        hovered: {
          labels: {
            fontColor: "#ffffff"
          },
          headers: {
            fontColor: "#212121"
          }
        }
      },
      waffle: {
        hovered: {
          fill: k
        }
      },
      defaultGanttHeader: {
        stroke: "#8f8f8f",
        background: {
          fill: "#ffffff"
        }
      },
      defaultDataGrid: {
        columnStroke: "#8f8f8f",
        rowStroke: "#8f8f8f",
        headerFill: "#ffffff",
        buttons: {
          normal: {
            fontColor: "#212121"
          }
        }
      },
      defaultTimeline: {
        columnStroke: "#8f8f8f",
        rowStroke: "#8f8f8f",
        holidaysFill: "#8f8f8f 0.5",
        weekendsFill: "#8f8f8f 0.5"
      },
      circularGauge: {
        fill: "#ffffff",
        stroke: "1 #616161",
        defaultAxisSettings: {
          fill: "#8f8f8f"
        },
        defaultRangeSettings: {
          fill: "#616161 0.8"
        },
        defaultPointerSettings: {
          knob: {
            fill: "#8f8f8f",
            stroke: "1 #616161"
          }
        }
      },
      barmekko: {
        defaultSeriesSettings: {
          mekko: {
            normal: {
              fill: c,
              stroke: "1 #ffffff",
              labels: b()
            },
            hovered: {
              fill: function(){
                return m.anychart.color.darken(c.call(this), .35)
              },
              stroke: "2 #212121"
            }
          }
        }
      },
      sparkline: {
        firstMarkers: {
          fill: n[
            0
          ]
        },
        lastMarkers: {
          fill: n[
            0
          ]
        },
        negativeMarkers: {
          fill: n[
            3
          ]
        },
        minMarkers: {
          fill: n[
            7
          ]
        },
        maxMarkers: {
          fill: n[
            3
          ]
        },
        defaultSeriesSettings: {
          base: {
            color: n[
              0
            ]
          },
          area: {
            stroke: "2 "+n[
              0
            ],
            fill: n[
              0
            ]+" 0.5"
          },
          column: {
            fill: n[
              0
            ],
            negativeFill: n[
              3
            ]
          },
          line: {
            stroke: "2 "+n[
              0
            ]
          },
          winLoss: {
            fill: n[
              0
            ],
            negativeFill: n[
              3
            ]
          }
        }
      },
      cartesian3dBase: {
        defaultSeriesSettings: {
          base: {
            hovered: {
              fill: k
            }
          },
          line2d: {
            hovered: {
              stroke: h
            }
          }
        }
      },
      graph: {
        labels: {
          fontColor: "#212121"
        },
        nodes: {
          normal: {
            fill: l,
            stroke: k
          },
          hovered: {
            fill: k,
            stroke: "2 #212121"
          }
        },
        edges: {
          stroke: k,
          hovered: {
            stroke: "2 #212121"
          }
        }
      },
      resource: {
        activities: {
          normal: {
            fill: n[
              4
            ],
            labels: {
              fontColor: "#ffffff"
            }
          },
          hovered: {
            fill: n[
              6
            ]
          }
        },
        conflicts: {
          fill: n[
            3
          ],
          labels: {
            fontColor: "#ffffff"
          }
        },
        resourceList: {
          background: {
            fill: "#ffffff"
          },
          descriptions: {
            fontColor: "#616161"
          },
          tags: {
            background: {
              fill: "#ffffff",
              stroke: "#8f8f8f"
            }
          },
          stroke: "#8f8f8f"
        },
        logo: {
          fill: "#ffffff",
          bottomStroke: "#8f8f8f"
        },
        timeLine: {
          stroke: "#8f8f8f"
        },
        grid: {
          horizontalStroke: "#8f8f8f",
          verticalStroke: "#8f8f8f"
        },
        splitterStroke: "#8f8f8f",
        background: {
          stroke: "#8f8f8f"
        }
      },
      quadrant: {
        defaultXAxisSettings: {
          stroke: "3 #616161"
        },
        defaultYAxisSettings: {
          stroke: "3 #616161"
        },
        crossing: {
          stroke: "1 #616161"
        },
        quarters: {
          rightTop: {
            fill: "#ffffff"
          },
          leftTop: {
            fill: "#ffffff"
          },
          leftBottom: {
            fill: "#ffffff"
          },
          rightBottom: {
            fill: "#ffffff"
          }
        }
      },
      map: {
        unboundRegions: {
          fill: "#ffffff",
          stroke: "1 #616161"
        }
      },
      defaultScrollBar: {
        backgroundFill: "#ffffff",
        backgroundStroke: "#8f8f8f",
        sliderFill: "#8f8f8f",
        sliderStroke: "#616161",
        mouseOverOpacity: 1,
        mouseOutOpacity: 1
      },
      dependencyWheel: {
        link: {
          normal: {
            fill: l
          }
        }
      },
      defaultColorRange: {
        stroke: "#616161",
        ticks: {
          stroke: "#616161"
        },
        minorTicks: {
          stroke: "#616161"
        }
      },
      ganttBase: {
        rowStroke: "#8f8f8f"
      },
      sankey: {
        node: {
          normal: {
            labels: b()
          }
        },
        flow: {
          normal: {
            fill: "#616161 0.8"
          }
        }
      },
      stock: {
        defaultPlotSettings: {
          palette: {
            type: "distinct",
            items: n
          }
        },
        scroller: {
          fill: "#8f8f8f",
          selectedFill: "#ffffff",
          outlineStroke: "1 #616161",
          xAxis: {
            minorTicks: {
              stroke: "#616161"
            }
          }
        },
        splitters: {
          normal: {
            stroke: "1 #8f8f8f"
          },
          hovered: {
            stroke: "2 #616161"
          }
        }
      }
    }
  }).call(this);
}).call(typeof window!=='undefined'?window: this);
